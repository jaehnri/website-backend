package journal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	// ResendKeyEnv is a secret of Resend, the service that sends the e-mails.
	ResendKeyEnv = "RESEND_KEY_ENV"

	// EmailEnv is where the e-mails go.
	EmailEnv = "EMAIL_ENV"

	// ResendEndpoint sends an e-mail.
	// See https://resend.com/docs/api-reference/emails/send-email.
	ResendEndpoint = "https://api.resend.com/emails"

	// EmailSender is an address that everyone can use, but only to write to themselves.
	// See https://resend.com/docs/knowledge-base/403-error-resend-dev-domain.
	EmailSender = "my journal <onboarding@resend.dev>"
)

// emailBody escapes what visitors write, so it can't have HTML. The button opens the writing
// page, which puts the drawing in the journal if I'm logged in.
var emailBody = template.Must(template.New("email").Parse(`
<div style="font-family: monospace; font-size: 14px; line-height: 1.5; text-align: center">
  <p>from {{or .Name "a friend"}} :)</p>
  <img src="cid:drawing" width="256" height="256" alt="a drawing" style="border: 1px solid black">
  {{with .Message}}<p style="white-space: pre-wrap">{{.}}</p>{{end}}
  <p><a href="https://www.joaohenri.io/write/#{{.ID}}" style="border: 1px solid black; color: black; display: inline-block; padding: 12px 24px; text-decoration: none">put it in the journal</a></p>
</div>
`))

// email shows me the drawings as soon as they arrive.
type email struct {
	key string
	to  string

	// endpoint is ResendEndpoint, except in tests.
	endpoint string
	client   *http.Client
}

// newEmail doesn't fail without the variables. In that case, there are no e-mails.
func newEmail() *email {
	return &email{
		key:      os.Getenv(ResendKeyEnv),
		to:       os.Getenv(EmailEnv),
		endpoint: ResendEndpoint,
		client:   &http.Client{Timeout: 5 * time.Second}, // The visitor is waiting
	}
}

// sendDrawing sends me a drawing, with the name and the message of who drew it.
func (e *email) sendDrawing(drawing *Drawing, picture []byte) error {
	if e.key == "" || e.to == "" {
		return nil
	}

	var html strings.Builder
	err := emailBody.Execute(&html, drawing)
	if err != nil {
		return err
	}

	name := drawing.Name
	if name == "" {
		name = "someone"
	}

	body, err := json.Marshal(map[string]any{
		"from":    EmailSender,
		"to":      e.to,
		"subject": name + " drew this for you!!",
		"html":    html.String(),
		"attachments": []map[string]any{{
			"filename":   drawing.Picture,
			"content":    picture,   // Becomes base64
			"content_id": "drawing", // For the <img> above
		}},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", e.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+e.key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		answer, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("resend returned %s: %s", resp.Status, answer)
	}

	return nil
}
