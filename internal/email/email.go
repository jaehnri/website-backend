// Package email sends e-mails to me with Resend.
package email

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const (
	// ResendKeyEnv is a secret of Resend.
	ResendKeyEnv = "RESEND_KEY_ENV"

	// ReceiverEnv is where the e-mails go.
	ReceiverEnv = "EMAIL_ENV"

	// ResendEndpoint sends an e-mail.
	// See https://resend.com/docs/api-reference/emails/send-email.
	ResendEndpoint = "https://api.resend.com/emails"

	// SenderAddress is an address that everyone can use, but only to write to themselves.
	// See https://resend.com/docs/knowledge-base/403-error-resend-dev-domain.
	SenderAddress = "onboarding@resend.dev"
)

var client = &http.Client{Timeout: 5 * time.Second} // Visitors are waiting

type Email struct {
	From        string // Only a name, like "my journal"
	Subject     string
	HTML        string
	Attachments []Attachment
}

type Attachment struct {
	Filename  string `json:"filename"`
	Content   []byte `json:"content"`    // Becomes base64
	ContentID string `json:"content_id"` // For an <img>
}

type Sender struct {
	Key      string
	Receiver string

	// Endpoint is ResendEndpoint, except in tests.
	Endpoint string
}

func NewSender() *Sender {
	return &Sender{
		Key:      os.Getenv(ResendKeyEnv),
		Receiver: os.Getenv(ReceiverEnv),
		Endpoint: ResendEndpoint,
	}
}

func (s *Sender) Send(email Email) error {
	if s.Key == "" || s.Receiver == "" {
		return fmt.Errorf("%s or %s isn't set", ResendKeyEnv, ReceiverEnv)
	}

	body, err := json.Marshal(map[string]any{
		"from":        email.From + " <" + SenderAddress + ">",
		"to":          s.Receiver,
		"subject":     email.Subject,
		"html":        email.HTML,
		"attachments": email.Attachments,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", s.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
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
