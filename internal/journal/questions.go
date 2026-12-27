package journal

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// QuestionsFile has what visitors asked me, from the oldest to the newest. A question
	// stays there until I answer it or throw it away.
	QuestionsFile = "journal/questions.json"

	// MaxQuestionLength is in characters. It's about a page.
	MaxQuestionLength = 2000

	// MaxWaitingQuestions is here for the same reason as MaxWaitingDrawings.
	MaxWaitingQuestions = 100
)

// Question is what a visitor asked me, or anything else that they wanted to say. Nobody else
// sees it, unless I quote it in the journal to answer it.
type Question struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	Name string    `json:"name,omitempty"` // Optional
	Text string    `json:"text"`

	// IsSecret means that I can't quote it in the journal.
	IsSecret bool `json:"is_secret,omitempty"`
}

// HandlePostQuestion receives a question from a visitor and leaves it waiting for me.
func (j *Journal) HandlePostQuestion(w http.ResponseWriter, r *http.Request) {
	// Any website can read the answer. CORS doesn't limit who can post.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	var req struct {
		Name     string `json:"name"`
		Text     string `json:"text"`
		IsSecret bool   `json:"is_secret"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxEntrySize)).Decode(&req)
	if err != nil {
		http.Error(w, "failed to parse the question", http.StatusBadRequest)
		return
	}

	name, text := strings.TrimSpace(req.Name), strings.TrimSpace(req.Text)
	if text == "" || utf8.RuneCountInString(text) > MaxQuestionLength || utf8.RuneCountInString(name) > MaxNameLength {
		http.Error(w, "a question needs a text with up to 2000 characters, and the name can have up to 50", http.StatusBadRequest)
		return
	}

	questions, _, err := readList[*Question](r.Context(), j.bucket, QuestionsFile)
	if err != nil {
		log.Println("failed to read the questions:", err)
		http.Error(w, "failed to save the question", http.StatusInternalServerError)
		return
	}
	if len(questions) >= MaxWaitingQuestions {
		http.Error(w, "too many questions are waiting", http.StatusServiceUnavailable)
		return
	}

	question := &Question{ID: newID(), Time: time.Now(), Name: name, Text: text, IsSecret: req.IsSecret}
	err = changeList(r.Context(), j.bucket, QuestionsFile, func(questions []*Question) []*Question {
		return append(questions, question)
	})
	if err != nil {
		log.Println("failed to save a question:", err)
		http.Error(w, "failed to save the question", http.StatusInternalServerError)
		return
	}

	// The question is safe already, so the visitor doesn't need to know if this fails
	err = j.emailQuestion(question)
	if err != nil {
		log.Println("failed to send an e-mail with a question:", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

// HandleGetQuestions returns the questions that wait for my answer.
func (j *Journal) HandleGetQuestions(w http.ResponseWriter, r *http.Request) {
	questions, _, err := readList[*Question](r.Context(), j.bucket, QuestionsFile)
	if err != nil {
		log.Println("failed to read the questions:", err)
		http.Error(w, "failed to read the questions", http.StatusInternalServerError)
		return
	}

	writeJSON(w, questions)
}

// HandleDeleteQuestion takes a question out of the list, after I answer it or if I don't want to.
func (j *Journal) HandleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	err := changeList(r.Context(), j.bucket, QuestionsFile, func(questions []*Question) []*Question {
		return slices.DeleteFunc(questions, func(q *Question) bool { return q.ID == r.PathValue("id") })
	})
	if err != nil {
		log.Println("failed to delete a question:", err)
		http.Error(w, "failed to delete the question", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
