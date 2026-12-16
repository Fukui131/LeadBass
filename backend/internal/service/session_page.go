package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/Fukui131/LeadBass/backend/internal/strictjson"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const cursorTime = "2006-01-02T15:04:05.000Z"

type SessionQuery struct {
	Limit        int
	Menu, Cursor string
}
type SessionPage struct {
	Items      []model.PracticeSession
	NextCursor *string
}

type sessionCursor struct {
	Version   int     `json:"v"`
	StartedAt string  `json:"started_at"`
	ID        string  `json:"id"`
	Menu      *string `json:"practice_menu_id"`
}

func encodeCursor(item model.PracticeSession, menu string) (string, error) {
	c := sessionCursor{Version: 1, StartedAt: item.StartedAt.UTC().Format(cursorTime), ID: item.ID.String()}
	if menu != "" {
		c.Menu = &menu
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(raw, menu string) (*repository.SessionBoundary, error) {
	if len(raw) > 512 {
		return nil, ErrInvalidSession
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return nil, ErrInvalidSession
	}
	var c sessionCursor
	if !strictjson.Object(data, map[string]any{"v": &c.Version, "started_at": &c.StartedAt, "id": &c.ID, "practice_menu_id": &c.Menu}) ||
		c.Version != 1 || (c.Menu == nil) != (menu == "") || c.Menu != nil && *c.Menu != menu {
		return nil, ErrInvalidSession
	}
	t, err := time.Parse(cursorTime, c.StartedAt)
	if err != nil || t.Year() < 1 || t.Format(cursorTime) != c.StartedAt {
		return nil, ErrInvalidSession
	}
	id, err := ParseSessionID(c.ID)
	if err != nil {
		return nil, err
	}
	return &repository.SessionBoundary{StartedAt: t, ID: id}, nil
}

func (s *PracticeSessionService) List(ctx context.Context, actor uuid.UUID, q SessionQuery) (SessionPage, error) {
	if actor == uuid.Nil {
		return SessionPage{}, ErrMissingActor
	}
	if q.Limit < 1 || q.Limit > 100 || q.Menu != "" && !validMenu(q.Menu) {
		return SessionPage{}, ErrInvalidSession
	}
	var before *repository.SessionBoundary
	var err error
	if q.Cursor != "" {
		before, err = decodeCursor(q.Cursor, q.Menu)
		if err != nil {
			return SessionPage{}, err
		}
	}
	var rows []model.PracticeSession
	err = s.users.transaction(ctx, actor, func(tx *gorm.DB) error {
		var err error
		rows, err = s.records.List(ctx, tx, actor, q.Menu, before, q.Limit)
		return err
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return SessionPage{}, err
	}
	page := SessionPage{Items: rows}
	if len(rows) > q.Limit {
		page.Items = rows[:q.Limit]
		next, err := encodeCursor(rows[q.Limit-1], q.Menu)
		if err != nil {
			return SessionPage{}, err
		}
		page.NextCursor = &next
	}
	return page, nil
}
