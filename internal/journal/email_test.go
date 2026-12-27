package journal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jaehnri/website-backend/internal/email"
)

// sentEmail is what Resend receives.
type sentEmail struct {
	To          string `json:"to"`
	Subject     string `json:"subject"`
	HTML        string `json:"html"`
	Attachments []struct {
		Content   []byte `json:"content"`
		ContentID string `json:"content_id"`
	} `json:"attachments"`
}

// receiveEmails returns a list that gets every e-mail that the journal sends.
func receiveEmails(t *testing.T, j *Journal) *[]*sentEmail {
	emails := &[]*sentEmail{}
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key := r.Header.Get("Authorization"); key != "Bearer my-key" {
			t.Errorf("got key %q", key)
		}
		email := &sentEmail{}
		if err := json.NewDecoder(r.Body).Decode(email); err != nil {
			t.Error(err)
		}
		*emails = append(*emails, email)
	}))
	t.Cleanup(resend.Close)

	j.email = &email.Sender{Key: "my-key", Receiver: "me@gmail.com", Endpoint: resend.URL}
	return emails
}

func TestDrawingEmails(t *testing.T) {
	j, _ := newTestJournal()
	received := receiveEmails(t, j)

	picture := testPNG(DrawingSize, DrawingSize)
	send(j.HandlePostDrawing, "POST", "", drawingRequest(picture, "Ana", "a cat <script>hi</script>"))
	send(j.HandlePostDrawing, "POST", "", drawingRequest(picture, "", ""))
	emails := *received
	if len(emails) != 2 {
		t.Fatalf("got %d e-mails, want 2", len(emails))
	}

	drawings := getDrawings(t, j)
	for i, want := range []struct{ subject, from, message string }{
		{"Ana drew this for you!!", "from Ana :)", "a cat &lt;script&gt;hi&lt;/script&gt;"},
		{"someone drew this for you!!", "from a friend :)", ""},
	} {
		got := emails[i]
		if got.To != "me@gmail.com" || got.Subject != want.subject {
			t.Errorf("got %q to %s, want %q", got.Subject, got.To, want.subject)
		}
		button := "https://www.joaohenri.io/write/#" + drawings[i].ID + `"`
		for _, part := range []string{want.from, want.message, button, `src="cid:drawing"`} {
			if !strings.Contains(got.HTML, part) {
				t.Errorf("%q isn't in %s", part, got.HTML)
			}
		}
		if len(got.Attachments) != 1 || got.Attachments[0].ContentID != "drawing" || string(got.Attachments[0].Content) != picture {
			t.Error("the drawing isn't in the e-mail")
		}
	}
}

// Visitors shouldn't see an error if only the e-mail fails.
func TestDrawingWithoutEmail(t *testing.T) {
	resend := httptest.NewServer(http.NotFoundHandler())
	defer resend.Close()

	j, _ := newTestJournal()
	j.email = &email.Sender{Key: "my-key", Receiver: "me@gmail.com", Endpoint: resend.URL}

	picture := testPNG(DrawingSize, DrawingSize)
	if status, body := send(j.HandlePostDrawing, "POST", "", drawingRequest(picture, "", "")); status != 204 {
		t.Errorf("got status %d: %s", status, body)
	}
	if len(getDrawings(t, j)) != 1 {
		t.Error("the drawing wasn't saved")
	}
}
