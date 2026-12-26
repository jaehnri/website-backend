package journal

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DrawingsFile has the drawings that wait for my approval, from the oldest to the newest.
	DrawingsFile = "journal/drawings.json"

	// DrawingSize is the width and the height of a drawing. The site shows it as
	// 256x256, but most phones have at least 2 pixels for each one of those.
	DrawingSize = 512

	// MaxDrawingSize is 1 MB. A cat has about 25 KB.
	MaxDrawingSize = 1 << 20

	// MaxNameLength and MaxMessageLength are in characters.
	MaxNameLength    = 50
	MaxMessageLength = 500

	// MaxWaitingDrawings keeps someone with too much free time from filling my bucket.
	MaxWaitingDrawings = 100
)

// Drawing is what a visitor drew for me. Nobody else sees it before I approve it.
type Drawing struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`

	// Name and Message are optional.
	Name    string `json:"name,omitempty"`
	Message string `json:"message,omitempty"`

	// Picture is a file in PicturesFolder. Its name is random and only I get it, so
	// nobody can open it before it's in the journal.
	Picture string `json:"picture"`
}

// HandlePostDrawing receives a drawing from a visitor and leaves it waiting for me.
func (j *Journal) HandlePostDrawing(w http.ResponseWriter, r *http.Request) {
	// Any website can read the answer. CORS doesn't limit who can post.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	var req struct {
		Picture []byte `json:"picture"` // A PNG, in base64
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxDrawingSize)).Decode(&req)
	if err != nil {
		http.Error(w, "failed to parse the drawing", http.StatusBadRequest)
		return
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(req.Picture))
	if err != nil || format != "png" || config.Width != DrawingSize || config.Height != DrawingSize {
		http.Error(w, "the drawing must be a PNG of 512x512 pixels", http.StatusBadRequest)
		return
	}

	name, message := strings.TrimSpace(req.Name), strings.TrimSpace(req.Message)
	if utf8.RuneCountInString(name) > MaxNameLength || utf8.RuneCountInString(message) > MaxMessageLength {
		http.Error(w, "the name must have up to 50 characters, and the message up to 500", http.StatusBadRequest)
		return
	}

	drawings, _, err := readList[*Drawing](r.Context(), j.bucket, DrawingsFile)
	if err != nil {
		log.Println("failed to read the drawings:", err)
		http.Error(w, "failed to save the drawing", http.StatusInternalServerError)
		return
	}
	if len(drawings) >= MaxWaitingDrawings {
		http.Error(w, "too many drawings are waiting", http.StatusServiceUnavailable)
		return
	}

	drawing := &Drawing{ID: newID(), Time: time.Now(), Name: name, Message: message}
	drawing.Picture, err = j.savePicture(r.Context(), req.Picture, config, format)
	if err == nil {
		err = changeList(r.Context(), j.bucket, DrawingsFile, func(drawings []*Drawing) []*Drawing {
			return append(drawings, drawing)
		})
	}
	if err != nil {
		log.Println("failed to save a drawing:", err)
		http.Error(w, "failed to save the drawing", http.StatusInternalServerError)
		return
	}

	// The drawing is safe already, so the visitor doesn't need to know if this fails
	err = j.email.sendDrawing(drawing, req.Picture)
	if err != nil {
		log.Println("failed to send an e-mail with a drawing:", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

// HandleGetDrawings returns the drawings that wait for my approval.
func (j *Journal) HandleGetDrawings(w http.ResponseWriter, r *http.Request) {
	drawings, _, err := readList[*Drawing](r.Context(), j.bucket, DrawingsFile)
	if err != nil {
		log.Println("failed to read the drawings:", err)
		http.Error(w, "failed to read the drawings", http.StatusInternalServerError)
		return
	}

	writeJSON(w, drawings)
}

// HandleApproveDrawing moves a drawing to the journal, in the date that the writing page
// sends. If it fails halfway, trying again finishes the job.
func (j *Journal) HandleApproveDrawing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Date string `json:"date"`
	}
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || !isDate(req.Date) {
		http.Error(w, "the drawing needs a date", http.StatusBadRequest)
		return
	}

	j.finishDrawing(w, r, func(ctx context.Context, drawing *Drawing) error {
		entry := &Entry{ID: drawing.ID, Date: req.Date, Drawing: drawing.Picture, Name: drawing.Name, Text: drawing.Message}
		return changeList(ctx, j.bucket, EntriesFile, func(entries []*Entry) []*Entry {
			return addEntry(entries, entry)
		})
	})
}

// HandleDeleteDrawing throws a drawing away.
func (j *Journal) HandleDeleteDrawing(w http.ResponseWriter, r *http.Request) {
	j.finishDrawing(w, r, func(ctx context.Context, drawing *Drawing) error {
		return j.bucket.delete(ctx, PicturesFolder+drawing.Picture)
	})
}

// finishDrawing does something with a drawing and takes it out of the waiting list.
func (j *Journal) finishDrawing(w http.ResponseWriter, r *http.Request, do func(context.Context, *Drawing) error) {
	isTheOne := func(d *Drawing) bool { return d.ID == r.PathValue("id") }

	drawings, _, err := readList[*Drawing](r.Context(), j.bucket, DrawingsFile)
	if err != nil {
		log.Println("failed to read the drawings:", err)
		http.Error(w, "failed to read the drawings", http.StatusInternalServerError)
		return
	}

	i := slices.IndexFunc(drawings, isTheOne)
	if i < 0 {
		http.Error(w, "no such drawing", http.StatusNotFound)
		return
	}

	err = do(r.Context(), drawings[i])
	if err == nil {
		err = changeList(r.Context(), j.bucket, DrawingsFile, func(drawings []*Drawing) []*Drawing {
			return slices.DeleteFunc(drawings, isTheOne)
		})
	}
	if err != nil {
		log.Println("failed to approve or delete a drawing:", err)
		http.Error(w, "failed to finish the drawing", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
