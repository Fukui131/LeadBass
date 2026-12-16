//go:build integration

package database_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const sessionsPath = "/api/v1/practice-sessions"

type sessionResponse struct {
	ID      uuid.UUID `json:"id"`
	Menu    string    `json:"practice_menu_id"`
	BPM     int       `json:"bpm"`
	Seconds int       `json:"duration_seconds"`
	Status  string    `json:"status"`
	Start   time.Time `json:"started_at"`
	End     time.Time `json:"ended_at"`
	Created time.Time `json:"created_at"`
}
type sessionResults struct {
	Items []sessionResponse `json:"items"`
	Next  *string           `json:"next_cursor"`
}

func sessionJSON(id uuid.UUID, bpm int) string {
	return fmt.Sprintf(`{"id":"%s","practice_menu_id":"first","bpm":%d,"duration_seconds":1,"status":"completed","started_at":"2025-01-02T00:00:00.1Z","ended_at":"2025-01-02T00:00:02Z"}`, id, bpm)
}

func (api testAPI) session(ctx context.Context, token, suffix, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	req := httptest.NewRequestWithContext(ctx, method, sessionsPath+suffix, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", uuid.NewString())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	return w
}

func (api testAPI) expectSession(t *testing.T, token, suffix, body string, status int) string {
	t.Helper()
	w := api.session(t.Context(), token, suffix, body)
	data := w.Body.String()
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(data, "user_id") {
		t.Fatalf("expected %d got %d %s", status, w.Code, data)
	}
	codes := map[int]string{400: "validation_error", 401: "unauthorized", 403: "forbidden", 404: "not_found", 409: "session_conflict", 500: "internal_error", 503: "service_unavailable"}
	if code := codes[status]; code != "" && data != `{"error":"`+code+`"}` {
		t.Fatalf("unexpected error response %q", data)
	}
	return data
}

func TestSessionHTTP(t *testing.T) {
	db, owner := connections(t)
	pool, err := db.DB()
	must(t, err)
	pool.SetMaxOpenConns(1)
	const origin = "http://localhost:3000"
	api := progressAPI(t, db, origin)
	a, b, id := fixture(t, owner), fixture(t, owner), uuid.New()
	ta, tb := api.sign(a, false), api.sign(b, false)
	body := sessionJSON(id, 30)
	detail := "/" + id.String()
	for _, op := range []struct{ suffix, body string }{{"", ""}, {detail, ""}, {"", body}} {
		for _, token := range []string{"", "bad", api.sign(uuid.Nil, false)} {
			api.expectSession(t, token, op.suffix, op.body, 401)
		}
		api.expectSession(t, api.sign(a, true), op.suffix, op.body, 403)
	}
	for _, method := range []string{"GET", "POST"} {
		req := httptest.NewRequest("OPTIONS", sessionsPath, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", method)
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		headers := strings.ToLower(w.Header().Get("Access-Control-Allow-Headers"))
		if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != origin || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), method) || !strings.Contains(headers, "authorization") || !strings.Contains(headers, "content-type") {
			t.Fatal("preflight failed")
		}
	}
	const empty = `{"items":[],"next_cursor":null}`
	if api.expectSession(t, ta, "", "", 200) != empty {
		t.Fatal("unexpected list")
	}
	api.expectSession(t, ta, detail, "", 404)
	api.expectSession(t, ta, "/bad", "", 400)
	for _, bad := range []string{
		sessionJSON(id, 29), sessionJSON(id, 221), strings.Replace(body, "first", "Bad!", 1),
		strings.Replace(body, "completed", "canceled", 1), strings.Replace(body, ".1Z", ".1000Z", 1),
		strings.Replace(body, "2025-", "2100-", 2), strings.Replace(body, ".1Z", "+09:00", 1),
		strings.Replace(body, "{", `{"user_id":"`+b.String()+`",`, 1), strings.Replace(body, `"duration_seconds":1`, `"duration_seconds":0`, 1),
	} {
		api.expectSession(t, ta, "", bad, 400)
	}
	api.expectSession(t, ta, "", strings.Replace(body, "first", "missing", 1), 404)
	assertRecords(t, owner, a, 0, 0, 0)
	assertRecords(t, owner, b, 0, 0, 0)
	first := api.expectSession(t, ta, "", body, 201)
	var item sessionResponse
	must(t, json.Unmarshal([]byte(first), &item))
	if item.ID != id || item.Menu != "first" || item.Created.IsZero() || item.BPM != 30 || item.Status != "completed" || item.Seconds != 1 {
		t.Fatal("response mismatch")
	}
	assertRecords(t, owner, a, 1, 0, 1)
	api.expectSession(t, tb, detail, "", 404)
	if api.expectSession(t, tb, "", "", 200) != empty {
		t.Fatal("other account visible")
	}
	assertRecords(t, owner, b, 0, 0, 0)
	other := strings.Replace(sessionJSON(id, 220), "completed", "interrupted", 1)
	second := api.expectSession(t, tb, "", other, 201)
	if second == first || api.expectSession(t, tb, detail, "", 200) != second {
		t.Fatal("same UUID not independent")
	}
	must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=false WHERE id='first'").Error)
	t.Cleanup(func() {
		must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=true WHERE id='first'").Error)
	})
	api.expectSession(t, ta, "", sessionJSON(uuid.New(), 60), 404)
	if api.expectSession(t, ta, "", strings.Replace(body, ".1Z", ".100Z", 1), 200) != first ||
		api.expectSession(t, ta, detail, "", 200) != first ||
		api.expectSession(t, ta, "?practice_menu_id=first", "", 200) != `{"items":[`+first+`],"next_cursor":null}` {
		t.Fatal("history changed")
	}
	api.expectSession(t, ta, "", other, 409)
	check(t, owner, "SELECT created_at=? AND bpm=30 FROM leadbass.practice_sessions WHERE user_id=? AND id=?", item.Created, a, id)
	check(t, db, "SELECT NOT EXISTS (SELECT 1 FROM leadbass.practice_sessions) AND NULLIF(current_setting('leadbass.user_id',true),'') IS NULL")
	r := repository.PracticeSessionRepository{}
	state(t, database.WithUserTransaction(t.Context(), db, a, func(tx *gorm.DB) error {
		row := practice(b)
		row.PracticeMenuID = "walk"
		_, _, err := r.Insert(t.Context(), tx, b, row)
		return err
	}), "42501")
	assertRecords(t, owner, b, 1, 0, 1)
}

func TestSessionConcurrent(t *testing.T) {
	db, owner := connections(t)
	api := progressAPI(t, db, "http://localhost:3000")
	type op struct {
		body   string
		lesson bool
	}
	for _, mode := range []string{"identical", "different", "multiple", "lesson"} {
		t.Run(mode, func(t *testing.T) {
			a, id := fixture(t, owner), uuid.New()
			token := api.sign(a, false)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			ops := make([]op, 8)
			for i := range ops {
				bpm := 60
				if mode == "different" {
					bpm += i % 2
				}
				if mode == "multiple" || mode == "lesson" {
					id = uuid.New()
				}
				if mode == "multiple" && i == 0 {
					bpm = 29
				}
				ops[i] = op{sessionJSON(id, bpm), mode == "lesson" && i == 0}
			}
			start := make(chan struct{})
			ready := make(chan struct{}, len(ops))
			done := make(chan *httptest.ResponseRecorder, len(ops))
			for _, req := range ops {
				go func() {
					ready <- struct{}{}
					select {
					case <-ctx.Done():
						return
					case <-start:
					}
					if req.lesson {
						done <- api.request(ctx, token, "/1", completion)
					} else {
						done <- api.session(ctx, token, "", req.body)
					}
				}()
			}
			for range ops {
				select {
				case <-ready:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			close(start)
			counts := map[int]int{}
			saved := ""
			for range ops {
				select {
				case w := <-done:
					counts[w.Code]++
					if (mode == "identical" || mode == "different") && w.Code < 300 {
						if saved != "" && saved != w.Body.String() {
							t.Fatal("different saved rows")
						}
						saved = w.Body.String()
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			switch mode {
			case "identical", "different":
				conflicts := 0
				if mode == "different" {
					conflicts = 4
				}
				if counts[201] != 1 || counts[200] != 7-conflicts || counts[409] != conflicts {
					t.Fatal(counts)
				}
				assertRecords(t, owner, a, 1, 0, 1)
				if api.expectSession(t, token, "/"+id.String(), "", 200) != saved {
					t.Fatal("overwritten record")
				}
			case "multiple":
				if counts[201] != 7 || counts[400] != 1 {
					t.Fatal(counts)
				}
				assertRecords(t, owner, a, 1, 0, 7)
			case "lesson":
				if counts[201] != 8 {
					t.Fatal(counts)
				}
				assertRecords(t, owner, a, 1, 1, 7)
			}
		})
	}
}

func TestSessionPaging(t *testing.T) {
	db, owner := connections(t)
	api := progressAPI(t, db, "http://localhost:3000")
	a, b := fixture(t, owner), fixture(t, owner)
	ta, tb := api.sign(a, false), api.sign(b, false)
	list := func(token, query string) sessionResults {
		t.Helper()
		var page sessionResults
		must(t, json.Unmarshal([]byte(api.expectSession(t, token, query, "", 200)), &page))
		return page
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=no", "limit=-1", "limit=1&limit=2", "cursor=?", "cursor=" + strings.Repeat("a", 513), "cursor=e30", "practice_menu_id=BAD", "from=2025-01-01", "to=2025-01-02", "user_id=ignored"} {
		api.expectSession(t, ta, "?"+q, "", 400)
	}
	var ids []string
	for i := 1; i <= 105; i++ {
		id := uuid.New()
		body := sessionJSON(id, 60)
		if i%2 == 0 {
			body = strings.Replace(body, "first", "walk", 1)
		}
		if i > 85 {
			body = strings.Replace(body, ".1Z", ".101Z", 1)
		}
		api.expectSession(t, ta, "", body, 201)
		ids = append(ids, id.String())
		if i == 1 || i == 19 || i == 20 || i == 21 || i == 100 {
			p := list(ta, "")
			if len(p.Items) != min(i, 20) || (p.Next != nil) != (i > 20) {
				t.Fatal("page boundary", i)
			}
		}
	}
	first := list(ta, "?limit=100")
	if len(first.Items) != 100 || first.Next == nil {
		t.Fatal("limit 100")
	}
	if page := list(tb, "?cursor="+*first.Next); len(page.Items) != 0 || page.Next != nil {
		t.Fatal("foreign cursor exposed data")
	}
	filter := list(ta, "?limit=1&practice_menu_id=walk")
	if len(filter.Items) != 1 || filter.Items[0].Menu != "walk" || filter.Next == nil {
		t.Fatal("bad filter")
	}
	api.expectSession(t, ta, "?practice_menu_id=first&cursor="+*filter.Next, "", 400)
	if page := list(ta, "?limit=100&practice_menu_id=walk&cursor="+*filter.Next); len(page.Items) != 51 || page.Next != nil {
		t.Fatal("filtered list")
	}
	if page := list(ta, "?practice_menu_id=missing"); len(page.Items) != 0 {
		t.Fatal("unknown filter must be empty")
	}
	slices.Sort(ids[:85])
	slices.Sort(ids[85:])
	slices.Reverse(ids)
	var got []string
	page := list(ta, "")
	// This newly inserted row belongs above the current boundary.
	newer := strings.Replace(sessionJSON(uuid.New(), 60), ".1Z", ".102Z", 1)
	api.expectSession(t, ta, "", newer, 201)
	for {
		for _, row := range page.Items {
			got = append(got, row.ID.String())
		}
		if page.Next == nil {
			break
		}
		if len(got) > 105 {
			t.Fatal("repeated page")
		}
		page = list(ta, "?limit=17&cursor="+*page.Next)
	}
	if !slices.Equal(got, ids) || list(ta, "?limit=1").Items[0].Start.Nanosecond() != 102000000 {
		t.Fatal("pagination gap, duplicate or order error")
	}
}

func TestSessionRollback(t *testing.T) {
	for _, mode := range []string{"error", "cancel", "disable", "existing", "commit"} {
		t.Run(mode, func(t *testing.T) {
			db, owner := connections(t)
			a := fixture(t, owner)
			api := progressAPI(t, db, "http://localhost:3000")
			token := api.sign(a, false)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			existing := mode == "existing" || mode == "commit"
			if existing {
				if api.request(ctx, token, "/1", completion).Code != 201 {
					t.Fatal("lesson setup")
				}
				api.expectSession(t, token, "", sessionJSON(uuid.New(), 60), 201)
			}
			const insert = "INSERT INTO leadbass.practice_sessions"
			if mode == "disable" {
				t.Cleanup(func() {
					must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=true WHERE id='first'").Error)
				})
				must(t, db.Callback().Query().Before("gorm:query").Register("test:retire", func(tx *gorm.DB) {
					if strings.HasPrefix(tx.Statement.SQL.String(), insert) {
						must(t, owner.Exec("UPDATE leadbass.practice_menus SET is_active=false WHERE id='first'").Error)
					}
				}))
			} else {
				must(t, db.Callback().Query().After("gorm:query").Register("test:interrupt", func(tx *gorm.DB) {
					if !strings.HasPrefix(tx.Statement.SQL.String(), insert) {
						return
					}
					if tx.RowsAffected != 1 {
						t.Fatal("expected real INSERT")
					}
					if mode == "cancel" {
						cancel()
					} else if mode == "commit" {
						// Abort the real transaction below GORM so the next
						// operation (COMMIT) reports the failure to the service.
						_, err := tx.Statement.ConnPool.ExecContext(ctx, "SELECT 1/0")
						state(t, err, "22012")
					} else {
						tx.AddError(errors.New("private DB failure"))
					}
				}))
			}
			w := api.session(ctx, token, "", sessionJSON(uuid.New(), 60))
			want := map[string]int{"cancel": 503, "error": 500, "existing": 500, "commit": 500, "disable": 404}
			if w.Code != want[mode] || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("status %d", w.Code)
			}
			if existing {
				assertRecords(t, owner, a, 1, 1, 1)
			} else {
				assertRecords(t, owner, a, 0, 0, 0)
			}
		})
	}
}
