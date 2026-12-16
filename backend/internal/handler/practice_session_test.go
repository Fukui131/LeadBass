package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestSessionBody(t *testing.T) {
	valid := `{"id":"` + uuid.NewString() + `","practice_menu_id":"first","bpm":30,"duration_seconds":1,"status":"completed","started_at":"2026-01-02T00:00:00Z","ended_at":"2026-01-02T00:00:01Z"}`
	for i, body := range []string{valid, "", "null", "{}", valid + "{}", valid + strings.Repeat(" ", 4096), valid[1:],
		strings.Replace(valid, "30", "30.0", 1), strings.Replace(valid, `"bpm"`, `"BPM"`, 1),
		strings.Replace(valid, `"bpm"`, `"bpm":60,"bpm"`, 1),
		strings.Replace(valid, "{", `{"user_id":"bad",`, 1),
		strings.Replace(valid, "{", `{"created_at":"bad",`, 1),
		strings.Replace(valid, `"status":"completed",`, "", 1),
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		if _, err := parseSession(c); (err == nil) != (i == 0) {
			t.Errorf("body case %d", i)
		}
	}
}
func TestSessionQuery(t *testing.T) {
	if q, err := parseSessionQuery(""); err != nil || q.Limit != 20 {
		t.Fatal(err)
	}
	for _, raw := range []string{"limit=", "limit=-1", "limit=0", "limit=101", "limit=2.0", "limit=a", "limit=1&limit=2", "from=2026-01-01", "user_id=a", "practice_menu_id=", "cursor=%FF%ZZ"} {
		if _, err := parseSessionQuery(raw); err == nil {
			t.Error(raw)
		}
	}
}
