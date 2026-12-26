package journal

import (
	"html/template"
	"strings"

	"github.com/jaehnri/website-backend/internal/email"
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

// emailDrawing shows me a drawing as soon as it arrives, with the name and the message of who
// drew it.
func (j *Journal) emailDrawing(drawing *Drawing, picture []byte) error {
	var html strings.Builder
	err := emailBody.Execute(&html, drawing)
	if err != nil {
		return err
	}

	name := drawing.Name
	if name == "" {
		name = "someone"
	}

	return j.email.Send(email.Email{
		From:    "my journal",
		Subject: name + " drew this for you!!",
		HTML:    html.String(),
		Attachments: []email.Attachment{{
			Filename:  drawing.Picture,
			Content:   picture,
			ContentID: "drawing", // For the <img> above
		}},
	})
}
