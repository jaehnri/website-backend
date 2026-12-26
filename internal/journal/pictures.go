package journal

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // Lets image.DecodeConfig read JPEGs
	_ "image/png"  // Lets image.DecodeConfig read PNGs
	"io"
	"log"
	"net/http"
	"strings"

	"cloud.google.com/go/storage"
)

const (
	// PicturesFolder is where the pictures are in the bucket.
	PicturesFolder = "journal/pictures/"

	// MaxPictureSize is 10 MB. It's more than enough, since the writing page makes the
	// pictures smaller before sending them.
	MaxPictureSize = 10 << 20
)

// HandlePostPicture saves a JPEG or a PNG and returns its name. An entry shows it with
// a line like ![my cat](name).
func (j *Journal) HandlePostPicture(w http.ResponseWriter, r *http.Request) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPictureSize))
	if err != nil {
		http.Error(w, "failed to read the picture", http.StatusBadRequest)
		return
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		http.Error(w, "not a JPEG or a PNG", http.StatusBadRequest)
		return
	}

	name, err := j.savePicture(r.Context(), content, config, format)
	if err != nil {
		log.Println("failed to save a picture:", err)
		http.Error(w, "failed to save the picture", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{"name": name})
}

// savePicture returns a name that ends with the size, as in <random>-800x600.jpeg. This
// way, the page can leave the right space for a picture before it loads.
func (j *Journal) savePicture(ctx context.Context, content []byte, config image.Config, format string) (string, error) {
	name := fmt.Sprintf("%s-%dx%d.%s", newID(), config.Width, config.Height, format)
	return name, j.bucket.write(ctx, PicturesFolder+name, content, 0)
}

// newID returns something that nobody can guess.
func newID() string {
	return strings.ToLower(rand.Text())
}

func (j *Journal) HandleGetPicture(w http.ResponseWriter, r *http.Request) {
	content, _, err := j.bucket.read(r.Context(), PicturesFolder+r.PathValue("name"))
	if errors.Is(err, storage.ErrObjectNotExist) {
		http.Error(w, "no such picture", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Println("failed to read a picture:", err)
		http.Error(w, "failed to read the picture", http.StatusInternalServerError)
		return
	}

	// Files never change, so browsers can keep them.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Write(content)
}
