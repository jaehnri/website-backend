// Package journal keeps the thoughts that I share on my site.
package journal

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jaehnri/website-backend/internal/email"
)

const (
	// EntriesFile has all the entries, from the newest to the oldest.
	EntriesFile = "journal/entries.json"

	// MaxEntrySize is 1 MB, which is a few hundred pages of text.
	MaxEntrySize = 1 << 20
)

// Entry is something that I wrote.
type Entry struct {
	ID string `json:"id"`

	// Date looks like 2026-12-21. It comes from the writing page, because it can
	// already be tomorrow where Cloud Run is.
	Date string `json:"date"`

	Title string `json:"title,omitempty"`
	Text  string `json:"text"`

	// Drawing is the picture that a visitor drew. In this case, Text is their message and
	// Name is who they are. Both are optional.
	Drawing string `json:"drawing,omitempty"`
	Name    string `json:"name,omitempty"`
}

type Journal struct {
	bucket bucket
	login  *login
	email  *email.Sender
}

func NewJournal() *Journal {
	return &Journal{
		bucket: newGCSBucket(),
		login:  newLogin(),
		email:  email.NewSender(),
	}
}

// HandleGetEntries returns all the entries, from the newest to the oldest.
func (j *Journal) HandleGetEntries(w http.ResponseWriter, r *http.Request) {
	// Any website can read this: the data is public and there are no logins.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	entries, _, err := readList[*Entry](r.Context(), j.bucket, EntriesFile)
	if err != nil {
		log.Println("failed to read the journal:", err)
		http.Error(w, "failed to read the journal", http.StatusInternalServerError)
		return
	}

	writeJSON(w, entries)
}

// HandlePutEntry saves an entry, new or not. The writing page chooses the ID, so
// that saving twice by accident doesn't make two entries.
func (j *Journal) HandlePutEntry(w http.ResponseWriter, r *http.Request) {
	entry := &Entry{}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxEntrySize)).Decode(entry)
	if err != nil {
		http.Error(w, "failed to parse the entry", http.StatusBadRequest)
		return
	}

	entry.ID = r.PathValue("id")
	if !isDate(entry.Date) || strings.TrimSpace(entry.Text) == "" && entry.Drawing == "" {
		http.Error(w, "an entry needs a date and a text or a drawing", http.StatusBadRequest)
		return
	}

	err = changeList(r.Context(), j.bucket, EntriesFile, func(entries []*Entry) []*Entry {
		return addEntry(entries, entry)
	})
	if err != nil {
		log.Println("failed to save an entry:", err)
		http.Error(w, "failed to save the entry", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (j *Journal) HandleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	err := changeList(r.Context(), j.bucket, EntriesFile, func(entries []*Entry) []*Entry {
		return slices.DeleteFunc(entries, func(e *Entry) bool { return e.ID == r.PathValue("id") })
	})
	if err != nil {
		log.Println("failed to delete an entry:", err)
		http.Error(w, "failed to delete the entry", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// addEntry replaces the entry with the same ID, if there's one. Entries from the same
// day keep their order.
func addEntry(entries []*Entry, entry *Entry) []*Entry {
	i := slices.IndexFunc(entries, func(e *Entry) bool { return e.ID == entry.ID })
	if i >= 0 {
		entries[i] = entry
	} else {
		entries = slices.Insert(entries, 0, entry)
	}

	slices.SortStableFunc(entries, func(a, b *Entry) int { return strings.Compare(b.Date, a.Date) })
	return entries
}

func isDate(date string) bool {
	_, err := time.Parse(time.DateOnly, date)
	return err == nil
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	err := json.NewEncoder(w).Encode(value)
	if err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
	}
}
