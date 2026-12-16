//go:build integration

package database_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/database"
	"github.com/Fukui131/LeadBass/backend/internal/handler"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/Fukui131/LeadBass/backend/internal/router"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const progressPath = "/api/v1/lesson-progress"
const completion = `{"completed":true}`

type testAPI struct {
	http.Handler
	sign func(uuid.UUID, bool) string
}

func progressAPI(t *testing.T, db *gorm.DB, origin string) testAPI {
	return testServer(t, db, origin, service.NewStatisticsService(service.NewUserService(db)))
}

func testServer(t *testing.T, db *gorm.DB, origin string, stats handler.Statistics) testAPI {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{
			"kid": "local", "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(key.X.FillBytes(make([]byte, 32))),
			"y": base64.RawURLEncoding.EncodeToString(key.Y.FillBytes(make([]byte, 32))),
		}}})
	}))
	t.Cleanup(jwks.Close)
	issuer := jwks.URL + "/auth/v1"
	verifier, err := auth.New(t.Context(), issuer, nil)
	must(t, err)
	sign := func(id uuid.UUID, anon bool) string {
		token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
			"iss": issuer, "aud": "authenticated", "exp": time.Now().Add(5 * time.Minute).Unix(), "sub": id.String(),
			"role": "authenticated", "is_anonymous": anon,
		})
		token.Header["kid"] = "local"
		raw, err := token.SignedString(key)
		must(t, err)
		return raw
	}
	users := service.NewUserService(db)
	engine := router.New([]string{origin}, nil, verifier, service.NewLessonProgressService(users), service.NewPracticeSessionService(users), stats)
	return testAPI{engine, sign}
}

func (api testAPI) request(ctx context.Context, token, suffix, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "PUT"
	}
	r := httptest.NewRequestWithContext(ctx, method, progressPath+suffix, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User-ID", uuid.NewString())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}

func TestProgressHTTP(t *testing.T) {
	db, owner := connections(t)
	a, b := fixture(t, owner), fixture(t, owner)
	const origin = "http://localhost:3000"
	api := progressAPI(t, db, origin)
	ta, tb := api.sign(a, false), api.sign(b, false)
	send := func(token, suffix, body string, status int) string {
		t.Helper()
		w := api.request(t.Context(), token, suffix, body)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	for _, req := range []struct{ suffix, body string }{{"", ""}, {"/1", completion}} {
		send("", req.suffix, req.body, 401)
		send("invalid", req.suffix, req.body, 401)
		send(api.sign(a, true), req.suffix, req.body, 403)
		send(api.sign(uuid.Nil, false), req.suffix, req.body, 401)
	}
	preflight := httptest.NewRequest("OPTIONS", progressPath+"/8", nil)
	preflight.Header.Set("Origin", origin)
	preflight.Header.Set("Access-Control-Request-Method", "PUT")
	preflight.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, preflight)
	if w.Code != 204 {
		t.Fatal("preflight failed")
	}
	me := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	me.Header.Set("Authorization", "Bearer "+ta)
	w = httptest.NewRecorder()
	api.ServeHTTP(w, me)
	if w.Code != 200 || w.Body.String() != `{"id":"`+a.String()+`","email":""}` {
		t.Fatal("me response changed")
	}
	const empty = `{"items":[]}`
	if send(ta, "", "", 200) != empty || send(ta, "", "", 200) != empty {
		t.Fatal("expected empty list")
	}
	send(ta, "/0", completion, 400)
	send(ta, "/1", `{"completed":true,"user_id":"`+b.String()+`"}`, 400)
	send(ta, "?user_id="+b.String(), "", 400)
	send(ta, "/99", completion, 404)
	assertRecords(t, owner, a, 0, 0, 0)
	first := send(ta, "/8", completion, 201)
	var saved time.Time
	must(t, owner.Raw("SELECT completed_at FROM leadbass.lesson_progress WHERE user_id=? AND lesson_id=8", a).Row().Scan(&saved))
	if first != `{"lesson_id":8,"completed_at":"`+saved.UTC().Format(time.RFC3339Nano)+`"}` {
		t.Fatal("unexpected saved record")
	}
	// A later transaction must keep the original timestamp even if a response was lost.
	time.Sleep(15 * time.Millisecond)
	if send(ta, "/8", completion, 200) != first {
		t.Fatal("replay changed the timestamp")
	}
	assertRecords(t, owner, a, 1, 1, 0)
	must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=false WHERE id=8").Error)
	t.Cleanup(func() { must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=true WHERE id=8").Error) })
	send(tb, "/8", completion, 404)
	if send(ta, "/8", completion, 200) != first || send(tb, "", "", 200) != empty {
		t.Fatal("inactive replay or isolation failed")
	}
	assertRecords(t, owner, b, 0, 0, 0)
	next := send(ta, "/1", completion, 201)
	if send(ta, "", "", 200) != `{"items":[`+next+","+first+`]}` {
		t.Fatal("unexpected list or order")
	}
	other := send(tb, "/1", completion, 201)
	if send(ta, "/1", completion, 200) != next || send(tb, "", "", 200) != `{"items":[`+other+`]}` {
		t.Fatal("replay crossed accounts")
	}
	third := send(tb, "/3", completion, 201)
	if send(ta, "", "", 200) != `{"items":[`+next+","+first+`]}` ||
		send(tb, "", "", 200) != `{"items":[`+other+","+third+`]}` {
		t.Fatal("unexpected cross-account visibility")
	}
	assertRecords(t, owner, b, 1, 2, 0)
	assertRecords(t, owner, a, 1, 2, 0)
	check(t, owner, "SELECT completed_at=? FROM leadbass.lesson_progress WHERE user_id=? AND lesson_id=8", saved, a)
}

func TestProgressDatabaseScope(t *testing.T) {
	db, owner := connections(t)
	pool, err := db.DB()
	must(t, err)
	pool.SetMaxOpenConns(1)
	ctx := t.Context()
	a, b := fixture(t, owner), fixture(t, owner)
	users := service.NewUserService(db)
	must(t, users.WithRecordSave(ctx, b, nil, func(tx *gorm.DB, actor uuid.UUID) error {
		record := practice(actor)
		return tx.Create(&record).Error
	}))
	api := progressAPI(t, db, "http://localhost:3000")
	if w := api.request(ctx, api.sign(b, false), "", ""); w.Code != 200 || w.Body.String() != `{"items":[]}` {
		t.Fatal("practice-only user must have empty progress")
	}
	repo := repository.LessonProgressRepository{}
	asB := func(tx *gorm.DB) error {
		_, _, err := repo.InsertCompleted(ctx, tx, b, 1)
		return err
	}
	state(t, database.WithUserTransaction(ctx, db, a, asB), "42501")
	state(t, db.Transaction(asB), "42501")
	assertRecords(t, owner, b, 1, 0, 1)
	if w := api.request(ctx, api.sign(a, false), "/1", completion); w.Code != 201 {
		t.Fatal("save after rollback failed")
	}
	check(t, db, `SELECT current_setting('transaction_isolation')='read committed'
		AND NULLIF(current_setting('leadbass.user_id',true),'') IS NULL
		AND NOT EXISTS(SELECT 1 FROM leadbass.lesson_progress)`)
	must(t, database.WithUserTransaction(ctx, db, b, func(tx *gorm.DB) error {
		_, found, err := repo.Find(ctx, tx, a, 1)
		if found {
			return errors.New("RLS exposed a different owner")
		}
		return err
	}))
}

func TestProgressConcurrentHTTP(t *testing.T) {
	db, owner := connections(t)
	a, b := fixture(t, owner), fixture(t, owner)
	api := progressAPI(t, db, "http://localhost:3000")
	ta, tb := api.sign(a, false), api.sign(b, false)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	type operation struct{ token, path string }
	type result struct {
		op operation
		w  *httptest.ResponseRecorder
	}
	run := func(ops []operation) map[int]int {
		ready := make(chan struct{}, len(ops))
		release := make(chan struct{})
		results := make(chan result, len(ops))
		for _, op := range ops {
			go func() {
				ready <- struct{}{}
				select {
				case <-release:
				case <-ctx.Done():
					return
				}
				results <- result{op, api.request(ctx, op.token, op.path, completion)}
			}()
		}
		for range ops {
			select {
			case <-ready:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
		close(release)
		counts := map[int]int{}
		var record string
		for range ops {
			select {
			case res := <-results:
				counts[res.w.Code]++
				if res.op.token == ta && res.op.path == "/1" {
					if record != "" && record != res.w.Body.String() {
						t.Fatal("different replay records")
					}
					record = res.w.Body.String()
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
		return counts
	}
	ops := make([]operation, 8)
	for i := range ops {
		ops[i] = operation{ta, "/1"}
	}
	if got := run(ops); got[201] != 1 || got[200] != 7 {
		t.Fatalf("same lesson: %v", got)
	}
	assertRecords(t, owner, a, 1, 1, 0)
	assertRecords(t, owner, b, 0, 0, 0)
	if got := run([]operation{{ta, "/2"}, {ta, "/3"}, {tb, "/2"}, {tb, "/99"}, {ta, "/1"}}); got[201] != 3 || got[404] != 1 || got[200] != 1 {
		t.Fatalf("mixed: %v", got)
	}
	assertRecords(t, owner, a, 1, 3, 0)
	assertRecords(t, owner, b, 1, 1, 0)
}

func TestProgressRollback(t *testing.T) {
	for _, mode := range []string{"write error", "cancel", "disable", "existing"} {
		t.Run(mode, func(t *testing.T) {
			db, owner := connections(t)
			id := fixture(t, owner)
			api := progressAPI(t, db, "http://localhost:3000")
			token := api.sign(id, false)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "existing" && api.request(ctx, token, "/1", completion).Code != 201 {
				t.Fatal("setup failed")
			}
			if mode == "disable" {
				t.Cleanup(func() { must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=true WHERE id=2").Error) })
			}
			// Interrupt after parent creation, before or after the real child INSERT.
			must(t, db.Callback().Query().Before("gorm:query").Register("test:disable", func(tx *gorm.DB) {
				if mode == "disable" && strings.HasPrefix(tx.Statement.SQL.String(), "INSERT INTO leadbass.lesson_progress") {
					must(t, owner.Exec("UPDATE leadbass.lessons SET is_active=false WHERE id=2").Error)
				}
			}))
			must(t, db.Callback().Query().After("gorm:query").Register("test:interrupt", func(tx *gorm.DB) {
				if !strings.HasPrefix(tx.Statement.SQL.String(), "INSERT INTO leadbass.lesson_progress") || mode == "disable" {
					return
				}
				if tx.RowsAffected != 1 {
					t.Fatal("expected insert before failure")
				}
				if mode == "cancel" {
					cancel()
				} else {
					tx.AddError(errors.New("injected private error"))
				}
			}))
			w := api.request(ctx, token, "/2", completion)
			want := 500
			if mode == "disable" {
				want = 404
			}
			if mode == "cancel" {
				want = 503
			}
			if w.Code != want || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("unexpected failure %d", w.Code)
			}
			if mode == "existing" {
				assertRecords(t, owner, id, 1, 1, 0)
				check(t, owner, "SELECT lesson_id=1 FROM leadbass.lesson_progress WHERE user_id=?", id)
			} else {
				assertRecords(t, owner, id, 0, 0, 0)
			}
		})
	}
}
