package spotify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
)

// call sends a request to the Spotify API. body is sent as JSON and the answer is
// decoded into out. Both are optional.
func (s *SpotifyClient) call(method, endpoint string, query url.Values, body, out any) error {
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return err
		}
	}

	address := endpoint
	if len(query) > 0 {
		address += "?" + query.Encode()
	}

	req, err := http.NewRequest(method, address, &payload)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		logRequestError(err)
		return err
	}
	defer resp.Body.Close()

	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Depending on the endpoint, success is 200, 201 or 204.
	if resp.StatusCode >= 300 {
		err := fmt.Errorf("spotify returned %s: %s", resp.Status, answer)
		log.Printf("failed to call %s %s: %v", method, endpoint, err)
		return err
	}

	if out == nil {
		return nil
	}

	return json.Unmarshal(answer, out)
}
