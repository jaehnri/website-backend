package spotify

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/jaehnri/website-backend/internal/email"
	spotifyapi "github.com/jaehnri/website-backend/pkg/spotify"
)

const AlbumsEndpoint = "https://api.spotify.com/v1/albums/"

// albumBody has a cover and a button that open the album.
var albumBody = template.Must(template.New("album").Parse(`
<div style="font-family: monospace; font-size: 14px; line-height: 1.5; text-align: center">
  <p>{{(index .Artists 0).Name}} - {{.Name}}</p>
  {{with .Images}}<a href="{{$.ExternalURLs.Spotify}}"><img src="{{(index . 0).URL}}" width="256" height="256" alt="its cover"></a>{{end}}
  <p><a href="{{.ExternalURLs.Spotify}}" style="border: 1px solid black; color: black; display: inline-block; padding: 12px 24px; text-decoration: none">listen to it</a></p>
</div>
`))

// HandleAlbum receives an album in QueueRequest format and e-mails it to me, since only
// songs can go to the queue. It answers like HandleQueue.
func (s *SpotifyClient) HandleAlbum(w http.ResponseWriter, r *http.Request) {
	// Any website can read the answer. CORS doesn't limit who can post.
	w.Header().Set("Access-Control-Allow-Origin", "*")

	var req QueueRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || !spotifyID.MatchString(req.ID) {
		http.Error(w, "id must be the ID of an album", http.StatusBadRequest)
		return
	}

	err = s.emailAlbum(req.ID)
	if err != nil {
		log.Println("failed to send an e-mail with an album:", err)
		http.Error(w, "failed to save the album", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(w).Encode(QueueResponse{Queued: false})
	if err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
	}
}

func (s *SpotifyClient) emailAlbum(id string) error {
	var album spotifyapi.Album
	err := s.call("GET", AlbumsEndpoint+id, nil, nil, &album)
	if err != nil {
		return err
	}
	if len(album.Artists) == 0 {
		return fmt.Errorf("album %s has no artists", id)
	}

	var html strings.Builder
	err = albumBody.Execute(&html, album)
	if err != nil {
		return err
	}

	return s.email.Send(email.Email{
		From:    "my website",
		Subject: "someone recommended " + album.Name + " to you!!",
		HTML:    html.String(),
	})
}
