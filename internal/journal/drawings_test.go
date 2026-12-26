package journal

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func drawingRequest(picture, name, message string) string {
	return fmt.Sprintf(`{"picture":%q,"name":%q,"message":%q}`, base64.StdEncoding.EncodeToString([]byte(picture)), name, message)
}

func getDrawings(t *testing.T, j *Journal) []*Drawing {
	_, body := send(j.HandleGetDrawings, "GET", "", "")
	var drawings []*Drawing
	if err := json.Unmarshal([]byte(body), &drawings); err != nil {
		t.Fatalf("got %s: %v", body, err)
	}
	return drawings
}

func TestDrawings(t *testing.T) {
	j, bucket := newTestJournal()
	picture := testPNG(DrawingSize, DrawingSize)
	for _, signature := range [][2]string{{" Ana ", " a cat "}, {"", ""}, {"", "a rude one"}} {
		if status, body := send(j.HandlePostDrawing, "POST", "", drawingRequest(picture, signature[0], signature[1])); status != 204 {
			t.Fatalf("got status %d: %s", status, body)
		}
	}

	drawings := getDrawings(t, j)
	if len(drawings) != 3 || drawings[0].Name != "Ana" || drawings[0].Message != "a cat" {
		t.Fatalf("got %d drawings, want 3 from the oldest to the newest", len(drawings))
	}
	if _, entries := send(j.HandleGetEntries, "GET", "", ""); entries != "[]" {
		t.Errorf("drawings are in the journal before I approve them: %s", entries)
	}

	cat, anonymous, rude := drawings[0], drawings[1], drawings[2]
	if status, _ := send(j.HandleApproveDrawing, "POST", cat.ID, `{"date":"2026-12-24"}`); status != 204 {
		t.Errorf("approving: got status %d, want 204", status)
	}
	if status, _ := send(j.HandleApproveDrawing, "POST", anonymous.ID, `{"date":"2026-12-25"}`); status != 204 {
		t.Errorf("approving without a name and a message: got status %d, want 204", status)
	}
	if status, _ := send(j.HandleDeleteDrawing, "DELETE", rude.ID, ""); status != 204 {
		t.Errorf("deleting: got status %d, want 204", status)
	}

	want := fmt.Sprintf(`[{"id":%q,"date":"2026-12-25","text":"","drawing":%q},{"id":%q,"date":"2026-12-24","text":"a cat","drawing":%q,"name":"Ana"}]`,
		anonymous.ID, anonymous.Picture, cat.ID, cat.Picture)
	if _, entries := send(j.HandleGetEntries, "GET", "", ""); entries != want {
		t.Errorf("got entries\n%s, want\n%s", entries, want)
	}
	if left := getDrawings(t, j); len(left) != 0 {
		t.Errorf("%d drawings are still waiting", len(left))
	}
	if _, exists := bucket.files[PicturesFolder+cat.Picture]; !exists {
		t.Error("the approved picture is gone")
	}
	if _, exists := bucket.files[PicturesFolder+rude.Picture]; exists {
		t.Error("the deleted picture is still there")
	}

	if status, _ := send(j.HandleApproveDrawing, "POST", cat.ID, `{"date":"2026-12-24"}`); status != 404 {
		t.Errorf("approving twice: got status %d, want 404", status)
	}
	if status, _ := send(j.HandleApproveDrawing, "POST", cat.ID, `{}`); status != 400 {
		t.Errorf("approving without a date: got status %d, want 400", status)
	}
}

func TestBadDrawings(t *testing.T) {
	tests := map[string]string{
		"not JSON":         "hi",
		"not a picture":    drawingRequest("<script>hi</script>", "", ""),
		"a JPEG":           drawingRequest(testJPEG(DrawingSize, DrawingSize), "", ""),
		"another size":     drawingRequest(testPNG(DrawingSize, 1), "", ""),
		"long name":        drawingRequest(testPNG(DrawingSize, DrawingSize), strings.Repeat("á", MaxNameLength+1), ""),
		"long message":     drawingRequest(testPNG(DrawingSize, DrawingSize), "", strings.Repeat("á", MaxMessageLength+1)),
		"too many letters": strings.Repeat(" ", MaxDrawingSize+1),
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			j, bucket := newTestJournal()
			if status, _ := send(j.HandlePostDrawing, "POST", "", body); status != 400 {
				t.Errorf("got status %d, want 400", status)
			}
			if len(bucket.files) != 0 {
				t.Error("it was saved anyway")
			}
		})
	}
}

func TestTooManyDrawings(t *testing.T) {
	j, bucket := newTestJournal()
	body := drawingRequest(testPNG(DrawingSize, DrawingSize), strings.Repeat("á", MaxNameLength), strings.Repeat("á", MaxMessageLength))
	for range MaxWaitingDrawings {
		send(j.HandlePostDrawing, "POST", "", body)
	}

	files := len(bucket.files)
	if status, _ := send(j.HandlePostDrawing, "POST", "", body); status != 503 {
		t.Errorf("got status %d, want 503", status)
	}
	if len(bucket.files) != files {
		t.Error("the picture was saved anyway")
	}
}
