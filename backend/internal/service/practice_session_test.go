package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func sampleSession() model.PracticeSession {
	start := time.Date(2026, 12, 16, 0, 0, 0, 100000000, time.UTC)
	return model.PracticeSession{ID: uuid.New(), PracticeMenuID: "first", BPM: 60, DurationSeconds: 1, Status: "completed", StartedAt: start, EndedAt: start.Add(time.Second)}
}

func TestSessionValidation(t *testing.T) {
	for _, v := range []struct {
		bpm, seconds int32
		elapsed      int64
		ok           bool
	}{
		{30, 1, 1000, true}, {220, 21600, 86400000, true}, {221, 1, 1000, false}, {29, 1, 1000, false},
		{60, 0, 1000, false}, {60, 21601, 86400000, false}, {60, 1, 86400001, false}, {60, 1, 999, false},
		{60, 1, 0, false}, {60, 1, -1, false}, {60, 1, 1001, true},
	} {
		s := sampleSession()
		s.BPM = v.bpm
		s.DurationSeconds = v.seconds
		s.EndedAt = s.StartedAt.Add(time.Duration(v.elapsed) * time.Millisecond)
		if validInput(s) != v.ok {
			t.Errorf("boundary %+v", v)
		}
	}
	for _, raw := range []string{"2026-02-29T00:00:00Z", "2026-01-01T01:00:00.0001Z", "2026-01-01T10:00:00+09:00", "0000-01-01T00:00:00Z", "2026-01-01T01:00:00,12Z"} {
		if _, err := ParseMoment(raw); err == nil {
			t.Error(raw)
		}
	}
	for _, raw := range []string{"bad", uuid.Nil.String(), "ffffffff-ffff-1fff-8fff-ffffffffffff", "ffffffff-ffff-4fff-ffff-ffffffffffff", "FFFFFFFF-FFFF-4FFF-8FFF-FFFFFFFFFFFF"} {
		if _, err := ParseSessionID(raw); err == nil {
			t.Fatal("invalid UUID accepted")
		}
	}
	a := sampleSession()
	b := a
	b.StartedAt = a.StartedAt.In(time.FixedZone("JST", 9*3600))
	b.CreatedAt = time.Now()
	if !sameSession(a, b) {
		t.Fatal("equivalent instants differ")
	}
	for _, change := range []func(*model.PracticeSession){
		func(s *model.PracticeSession) { s.BPM++ }, func(s *model.PracticeSession) { s.PracticeMenuID = "walk" },
		func(s *model.PracticeSession) { s.DurationSeconds++ }, func(s *model.PracticeSession) { s.Status = "interrupted" },
		func(s *model.PracticeSession) { s.StartedAt = s.StartedAt.Add(-time.Millisecond) }, func(s *model.PracticeSession) { s.EndedAt = s.EndedAt.Add(time.Millisecond) },
	} {
		changed := a
		change(&changed)
		if sameSession(a, changed) {
			t.Fatal("conflict missed")
		}
	}
}

func TestSessionCursor(t *testing.T) {
	s := sampleSession()
	raw, err := encodeCursor(s, "first")
	if err != nil {
		t.Fatal(err)
	}
	b, err := decodeCursor(raw, "first")
	if err != nil || b.ID != s.ID || !b.StartedAt.Equal(s.StartedAt) {
		t.Fatal("cursor roundtrip")
	}
	if _, err := decodeCursor(raw, ""); err == nil {
		t.Fatal("filter changed")
	}
	enc := base64.RawURLEncoding
	data, _ := enc.DecodeString(raw)
	for _, bad := range []string{"null", "{}", "[]", string(data) + "{}",
		strings.Replace(string(data), `"v":1`, `"v":1,"v":1`, 1),
		strings.Replace(string(data), `"v":1`, `"v":2`, 1),
		strings.Replace(string(data), `"v":1`, `"v":1,"x":1`, 1),
		strings.Replace(string(data), ".100Z", ".1Z", 1),
		strings.Replace(string(data), s.ID.String(), "bad", 1),
		strings.Replace(string(data), `,"practice_menu_id":"first"`, "", 1),
	} {
		if _, err := decodeCursor(enc.EncodeToString([]byte(bad)), "first"); err == nil {
			t.Fatal("invalid cursor accepted")
		}
	}
}

type sessionStub struct {
	sessionRepository
	saved model.PracticeSession
	mode  string
	reads int
}

func (p *sessionStub) Find(context.Context, *gorm.DB, uuid.UUID, uuid.UUID) (model.PracticeSession, bool, error) {
	p.reads++
	return p.saved, p.mode == "replay" || p.mode == "conflict" || p.mode == "race" && p.reads == 2, nil
}
func (p *sessionStub) Active(context.Context, *gorm.DB, string) (bool, error) {
	return p.mode != "inactive" && p.mode != "replay", nil
}
func (p *sessionStub) Insert(_ context.Context, _ *gorm.DB, _ uuid.UUID, in model.PracticeSession) (model.PracticeSession, bool, error) {
	if p.mode == "db" {
		return model.PracticeSession{}, false, sql.ErrConnDone
	}
	return in, p.mode != "race" && p.mode != "retired", nil
}

func TestSaveSession(t *testing.T) {
	for _, tc := range []struct {
		mode string
		err  error
	}{
		{"new", nil}, {"future", ErrInvalidSession}, {"replay", nil}, {"race", nil}, {"inactive", ErrSessionNotFound},
		{"retired", ErrSessionNotFound}, {"conflict", ErrSessionConflict}, {"db", sql.ErrConnDone}, {"commit", sql.ErrTxDone}, {"cancel", context.Canceled},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			row := sampleSession()
			p := &sessionStub{saved: row, mode: tc.mode}
			if tc.mode == "conflict" {
				p.saved.BPM++
			}
			users := &UserService{users: testUsers{func(string, context.Context, *gorm.DB, uuid.UUID) error { return nil }}, transaction: func(_ context.Context, _ uuid.UUID, fn func(*gorm.DB) error, _ ...*sql.TxOptions) error {
				if err := fn(&gorm.DB{}); err != nil {
					return err
				}
				if tc.mode == "commit" {
					return sql.ErrTxDone
				}
				return nil
			}}
			s := PracticeSessionService{users: users, records: p}
			received := row.EndedAt.Add(-5 * time.Minute)
			if tc.mode == "future" || tc.mode == "replay" {
				received = received.Add(-time.Millisecond)
			}
			if tc.mode == "cancel" {
				cancel()
			}
			got, created, err := s.Save(ctx, uuid.New(), row, received)
			if !errors.Is(err, tc.err) || created != (tc.mode == "new") || err == nil && !sameSession(row, got) || err != nil && got != (model.PracticeSession{}) {
				t.Fatalf("created=%v err=%v", created, err)
			}
		})
	}
}

func (p *sessionStub) List(context.Context, *gorm.DB, uuid.UUID, string, *repository.SessionBoundary, int) ([]model.PracticeSession, error) {
	return nil, nil
}
func TestReadSessions(t *testing.T) {
	users := &UserService{transaction: func(_ context.Context, _ uuid.UUID, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
		if len(opts) != 1 || !opts[0].ReadOnly {
			t.Fatal("write transaction on read")
		}
		return fn(&gorm.DB{})
	}}
	s := PracticeSessionService{users: users, records: &sessionStub{}}
	if page, err := s.List(t.Context(), uuid.New(), SessionQuery{Limit: 20}); err != nil || len(page.Items) > 0 || page.NextCursor != nil {
		t.Fatal(err)
	}
	if _, err := s.Detail(t.Context(), uuid.New(), uuid.New()); !errors.Is(err, ErrSessionNotFound) {
		t.Fatal(err)
	}
}
