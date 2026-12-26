package journal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cloud.google.com/go/storage"
	"github.com/jaehnri/website-backend/internal/email"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/idtoken"
)

type file struct {
	content    string
	generation int64
}

// fakeBucket keeps files in memory.
type fakeBucket struct {
	files map[string]file

	// beforeWrite runs in the middle of a change, to simulate someone else's.
	beforeWrite func()
}

func (b *fakeBucket) read(_ context.Context, name string) ([]byte, int64, error) {
	f, exists := b.files[name]
	if !exists {
		return nil, 0, storage.ErrObjectNotExist
	}
	return []byte(f.content), f.generation, nil
}

func (b *fakeBucket) write(_ context.Context, name string, content []byte, generation int64) error {
	if b.beforeWrite != nil {
		beforeWrite := b.beforeWrite
		b.beforeWrite = nil
		beforeWrite()
	}

	if b.files[name].generation != generation {
		return &googleapi.Error{Code: http.StatusPreconditionFailed}
	}
	b.files[name] = file{string(content), generation + 1}
	return nil
}

func (b *fakeBucket) delete(_ context.Context, name string) error {
	delete(b.files, name)
	return nil
}

// newTestJournal returns an empty journal. Tokens are e-mails, except for "expired".
func newTestJournal() (*Journal, *fakeBucket) {
	b := &fakeBucket{files: map[string]file{}}
	return &Journal{
		bucket: b,
		login: &login{
			clientID: "my-site",
			emails:   []string{"me@gmail.com", "me@work.com"},
			validate: func(_ context.Context, token, clientID string) (*idtoken.Payload, error) {
				if clientID != "my-site" || !strings.Contains(token, "@") {
					return nil, errors.New("bad token")
				}
				email, unverified := strings.CutPrefix(token, "unverified:")
				return &idtoken.Payload{Claims: map[string]any{"email": email, "email_verified": !unverified}}, nil
			},
		},
		email: &email.Sender{},
	}, b
}

// send calls a handler and returns the status and the body.
func send(handler http.HandlerFunc, method, id, body string) (int, string) {
	r := httptest.NewRequest(method, "/journal/"+id, strings.NewReader(body))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	handler(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

func TestEntries(t *testing.T) {
	j, _ := newTestJournal()
	put := func(id, body string) func() (int, string) {
		return func() (int, string) { return send(j.HandlePutEntry, "PUT", id, body) }
	}
	remove := func(id string) func() (int, string) {
		return func() (int, string) { return send(j.HandleDeleteEntry, "DELETE", id, "") }
	}

	const (
		a       = `{"id":"a","date":"2026-12-21","title":"tea","text":"green tea"}`
		b       = `{"id":"b","date":"2026-12-24","text":"hi"}`
		c       = `{"id":"c","date":"2026-12-21","text":"same day"}`
		changed = `{"id":"a","date":"2026-12-21","text":"black tea"}`
	)

	steps := []struct {
		name        string
		request     func() (int, string)
		wantStatus  int
		wantEntries string
	}{
		{"first entry", put("a", a), 204, "[" + a + "]"},
		{"newest goes first", put("b", b), 204, "[" + b + "," + a + "]"},
		{"last one of the day goes first", put("c", c), 204, "[" + b + "," + c + "," + a + "]"},
		{"saving again doesn't repeat it", put("c", c), 204, "[" + b + "," + c + "," + a + "]"},
		{"changed ones stay where they were", put("a", changed), 204, "[" + b + "," + c + "," + changed + "]"},
		{"no text", put("d", `{"date":"2026-12-21","text":" "}`), 400, "[" + b + "," + c + "," + changed + "]"},
		{"no date", put("d", `{"text":"hi"}`), 400, "[" + b + "," + c + "," + changed + "]"},
		{"not JSON", put("d", "hi"), 400, "[" + b + "," + c + "," + changed + "]"},
		{"delete", remove("b"), 204, "[" + c + "," + changed + "]"},
		{"delete again", remove("b"), 204, "[" + c + "," + changed + "]"},
		{"delete the rest", remove("a"), 204, "[" + c + "]"},
		{"empty", remove("c"), 204, "[]"},
	}

	if _, entries := send(j.HandleGetEntries, "GET", "", ""); entries != "[]" {
		t.Errorf("new journal: got %s, want []", entries)
	}
	for _, step := range steps {
		status, _ := step.request()
		if status != step.wantStatus {
			t.Errorf("%s: got status %d, want %d", step.name, status, step.wantStatus)
		}
		if _, entries := send(j.HandleGetEntries, "GET", "", ""); entries != step.wantEntries {
			t.Errorf("%s: got entries\n%s, want\n%s", step.name, entries, step.wantEntries)
		}
	}
}

// If I save from two tabs at the same time, both entries have to survive.
func TestChangesAtTheSameTime(t *testing.T) {
	j, bucket := newTestJournal()
	bucket.beforeWrite = func() {
		send(j.HandlePutEntry, "PUT", "phone", `{"date":"2026-12-21","text":"from my phone"}`)
	}
	send(j.HandlePutEntry, "PUT", "laptop", `{"date":"2026-12-21","text":"from my laptop"}`)

	_, entries := send(j.HandleGetEntries, "GET", "", "")
	if !strings.Contains(entries, "from my phone") || !strings.Contains(entries, "from my laptop") {
		t.Errorf("lost an entry: %s", entries)
	}
}

// A file that can't be read must not become an empty journal.
func TestBrokenFile(t *testing.T) {
	j, bucket := newTestJournal()
	bucket.files[EntriesFile] = file{"not JSON", 1}

	if status, _ := send(j.HandleGetEntries, "GET", "", ""); status != 500 {
		t.Errorf("reading: got status %d, want 500", status)
	}
	if status, _ := send(j.HandlePutEntry, "PUT", "a", `{"date":"2026-12-21","text":"hi"}`); status != 500 {
		t.Errorf("writing: got status %d, want 500", status)
	}
	if content := bucket.files[EntriesFile].content; content != "not JSON" {
		t.Errorf("the file was replaced with %s", content)
	}
}
