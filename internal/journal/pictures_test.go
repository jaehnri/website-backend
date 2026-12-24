package journal

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func testPNG(width, height int) string {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height)))
	return b.String()
}

func testJPEG(width, height int) string {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, width, height)), nil)
	return b.String()
}

func TestPictures(t *testing.T) {
	tests := map[string]struct {
		picture    string
		wantStatus int
		wantBody   string
		wantType   string
	}{
		"JPEG":          {testJPEG(80, 60), 200, `^{"name":"[a-z0-9]{26}-80x60\.jpeg"}$`, "image/jpeg"},
		"PNG":           {testPNG(6, 8), 200, `^{"name":"[a-z0-9]{26}-6x8\.png"}$`, "image/png"},
		"not a picture": {"<script>hi</script>", 400, "^not a JPEG or a PNG$", ""},
		"too big":       {strings.Repeat("a", MaxPictureSize+1), 400, "^failed to read the picture$", ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			j, bucket := newTestJournal()

			status, body := send(j.HandlePostPicture, "POST", "", tt.picture)
			if status != tt.wantStatus {
				t.Fatalf("got status %d, want %d", status, tt.wantStatus)
			}
			if !regexp.MustCompile(tt.wantBody).MatchString(body) {
				t.Fatalf("got body %s, want %s", body, tt.wantBody)
			}
			if status != 200 {
				if len(bucket.files) != 0 {
					t.Error("it was saved anyway")
				}
				return
			}

			r := httptest.NewRequest("GET", "/journal/pictures/a", nil)
			r.SetPathValue("name", strings.Split(body, `"`)[3])
			w := httptest.NewRecorder()
			j.HandleGetPicture(w, r)
			if w.Code != 200 || w.Body.String() != tt.picture {
				t.Errorf("got status %d and %d bytes, want the same picture", w.Code, w.Body.Len())
			}
			if contentType := w.Result().Header.Get("Content-Type"); contentType != tt.wantType {
				t.Errorf("got type %s, want %s", contentType, tt.wantType)
			}
		})
	}
}

func TestPictureThatDoesNotExist(t *testing.T) {
	j, _ := newTestJournal()
	if status, _ := send(j.HandleGetPicture, "GET", "", ""); status != 404 {
		t.Errorf("got status %d, want 404", status)
	}
}
