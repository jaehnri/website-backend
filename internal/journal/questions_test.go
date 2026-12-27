package journal

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func getQuestions(t *testing.T, j *Journal) []*Question {
	_, body := send(j.HandleGetQuestions, "GET", "", "")
	var questions []*Question
	if err := json.Unmarshal([]byte(body), &questions); err != nil {
		t.Fatalf("got %s: %v", body, err)
	}
	return questions
}

func TestQuestions(t *testing.T) {
	j, _ := newTestJournal()
	if _, body := send(j.HandleGetQuestions, "GET", "", ""); body != "[]" {
		t.Errorf("no questions yet: got %s, want []", body)
	}

	for _, question := range []string{
		`{"name":" Ana ","text":" what's your favorite color?\n\nmine is green "}`,
		`{"name":"","text":"i like your cat","is_secret":true}`,
	} {
		if status, body := send(j.HandlePostQuestion, "POST", "", question); status != 204 {
			t.Fatalf("got status %d: %s", status, body)
		}
	}

	questions := getQuestions(t, j)
	if len(questions) != 2 {
		t.Fatalf("got %d questions, want 2", len(questions))
	}
	color, secret := questions[0], questions[1]
	if color.Name != "Ana" || color.Text != "what's your favorite color?\n\nmine is green" || color.IsSecret {
		t.Errorf("got %+v", color)
	}
	if secret.Name != "" || secret.Text != "i like your cat" || !secret.IsSecret {
		t.Errorf("got %+v", secret)
	}
	if _, entries := send(j.HandleGetEntries, "GET", "", ""); entries != "[]" {
		t.Errorf("questions are in the journal: %s", entries)
	}

	// Deleting twice is fine
	for range 2 {
		if status, _ := send(j.HandleDeleteQuestion, "DELETE", color.ID, ""); status != 204 {
			t.Errorf("deleting: got status %d, want 204", status)
		}
		if left := getQuestions(t, j); len(left) != 1 || left[0].ID != secret.ID {
			t.Errorf("%d questions are waiting, want only the secret", len(left))
		}
	}
}

func TestBadQuestions(t *testing.T) {
	tests := map[string]string{
		"not JSON":    "hi",
		"no text":     `{"name":"Ana"}`,
		"only spaces": `{"text":" \n "}`,
		"long text":   fmt.Sprintf(`{"text":%q}`, strings.Repeat("á", MaxQuestionLength+1)),
		"long name":   fmt.Sprintf(`{"text":"hi","name":%q}`, strings.Repeat("á", MaxNameLength+1)),
		"too big":     strings.Repeat(" ", MaxEntrySize+1),
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			j, bucket := newTestJournal()
			if status, _ := send(j.HandlePostQuestion, "POST", "", body); status != 400 {
				t.Errorf("got status %d, want 400", status)
			}
			if len(bucket.files) != 0 {
				t.Error("it was saved anyway")
			}
		})
	}
}

func TestTooManyQuestions(t *testing.T) {
	j, _ := newTestJournal()
	body := fmt.Sprintf(`{"text":%q,"name":%q}`, strings.Repeat("á", MaxQuestionLength), strings.Repeat("á", MaxNameLength))
	for range MaxWaitingQuestions {
		send(j.HandlePostQuestion, "POST", "", body)
	}

	if status, _ := send(j.HandlePostQuestion, "POST", "", body); status != 503 {
		t.Errorf("got status %d, want 503", status)
	}
	if left := getQuestions(t, j); len(left) != MaxWaitingQuestions {
		t.Errorf("%d questions are waiting, want %d", len(left), MaxWaitingQuestions)
	}
}

func TestQuestionEmails(t *testing.T) {
	const button = `href="https://www.joaohenri.io/write/"`
	tests := map[string]struct {
		question    string
		wantSubject string
		wantHTML    []string
		wantButton  bool
	}{
		"question": {`{"name":"Ana","text":"tea or <b>coffee</b>?"}`, "Ana asked you something!!", []string{"from Ana", "tea or &lt;b&gt;coffee&lt;/b&gt;?"}, true},
		"no name":  {`{"text":"hi"}`, "someone asked you something!!", []string{"from a friend", "hi"}, true},
		"secret":   {`{"name":"Ana","text":"hi","is_secret":true}`, "Ana told you a secret!!", []string{"from Ana", "hi"}, false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			j, _ := newTestJournal()
			emails := receiveEmails(t, j)
			send(j.HandlePostQuestion, "POST", "", tt.question)
			if len(*emails) != 1 {
				t.Fatalf("got %d e-mails, want 1", len(*emails))
			}

			got := (*emails)[0]
			if got.Subject != tt.wantSubject {
				t.Errorf("got subject %q, want %q", got.Subject, tt.wantSubject)
			}
			for _, part := range tt.wantHTML {
				if !strings.Contains(got.HTML, part) {
					t.Errorf("%q isn't in %s", part, got.HTML)
				}
			}
			if strings.Contains(got.HTML, button) != tt.wantButton {
				t.Errorf("has a button: %t, want %t", !tt.wantButton, tt.wantButton)
			}
		})
	}
}
