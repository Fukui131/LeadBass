package service

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidSession  = errors.New("invalid practice session or query")
	ErrSessionNotFound = errors.New("practice session or menu not found")
	ErrSessionConflict = errors.New("practice session has different content")
	menuPattern        = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
	momentPattern      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,3})?Z$`)
)

func validMenu(menu string) bool       { return len(menu) <= 64 && menuPattern.MatchString(menu) }
func validSessionID(id uuid.UUID) bool { return id.Version() == 4 && id.Variant() == uuid.RFC4122 }

func ParseSessionID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || !validSessionID(id) || id.String() != raw {
		return uuid.Nil, ErrInvalidSession
	}
	return id, nil
}

func ParseMoment(raw string) (time.Time, error) {
	if !momentPattern.MatchString(raw) {
		return time.Time{}, ErrInvalidSession
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || t.Year() < 1 {
		return time.Time{}, ErrInvalidSession
	}
	return t.UTC(), nil
}

func validInput(in model.PracticeSession) bool {
	elapsed := in.EndedAt.Sub(in.StartedAt)
	return validSessionID(in.ID) && validMenu(in.PracticeMenuID) &&
		in.BPM >= 30 && in.BPM <= 220 && in.DurationSeconds >= 1 && in.DurationSeconds <= 21600 &&
		(in.Status == "completed" || in.Status == "interrupted") &&
		in.StartedAt.Year() >= 1 && in.EndedAt.Year() <= 9999 &&
		in.StartedAt.Nanosecond()%1e6 == 0 && in.EndedAt.Nanosecond()%1e6 == 0 &&
		elapsed >= time.Duration(in.DurationSeconds)*time.Second && elapsed <= 24*time.Hour
}

func sameSession(a, b model.PracticeSession) bool {
	return a.PracticeMenuID == b.PracticeMenuID && a.BPM == b.BPM &&
		a.DurationSeconds == b.DurationSeconds && a.Status == b.Status &&
		a.StartedAt.UnixMilli() == b.StartedAt.UnixMilli() && a.EndedAt.UnixMilli() == b.EndedAt.UnixMilli()
}

type sessionRepository interface {
	Find(context.Context, *gorm.DB, uuid.UUID, uuid.UUID) (model.PracticeSession, bool, error)
	Active(context.Context, *gorm.DB, string) (bool, error)
	Insert(context.Context, *gorm.DB, uuid.UUID, model.PracticeSession) (model.PracticeSession, bool, error)
	List(context.Context, *gorm.DB, uuid.UUID, string, *repository.SessionBoundary, int) ([]model.PracticeSession, error)
}

type PracticeSessionService struct {
	users   *UserService
	records sessionRepository
}

func NewPracticeSessionService(users *UserService) *PracticeSessionService {
	return &PracticeSessionService{users: users, records: repository.PracticeSessionRepository{}}
}

// Save checks time-independent constraints first. A replay is valid even when
// the menu has since been retired or the receiving clock has moved backwards.
func (s *PracticeSessionService) Save(ctx context.Context, actor uuid.UUID, input model.PracticeSession, received time.Time) (model.PracticeSession, bool, error) {
	var row model.PracticeSession
	if actor == uuid.Nil {
		return row, false, ErrMissingActor
	}
	input.StartedAt = input.StartedAt.UTC()
	input.EndedAt = input.EndedAt.UTC()
	if !validInput(input) {
		return row, false, ErrInvalidSession
	}
	var found, created bool
	lookup := func(tx *gorm.DB, owner uuid.UUID) error {
		var err error
		row, found, err = s.records.Find(ctx, tx, owner, input.ID)
		if err != nil {
			return err
		}
		if found && !sameSession(row, input) {
			return ErrSessionConflict
		}
		return nil
	}
	validate := func(tx *gorm.DB, owner uuid.UUID) error {
		if err := lookup(tx, owner); err != nil || found {
			return err
		}
		if input.EndedAt.After(received.Add(5 * time.Minute)) {
			return ErrInvalidSession
		}
		active, err := s.records.Active(ctx, tx, input.PracticeMenuID)
		if err != nil {
			return err
		}
		if !active {
			return ErrSessionNotFound
		}
		return nil
	}
	save := func(tx *gorm.DB, owner uuid.UUID) error {
		if found {
			return nil
		}
		var err error
		row, created, err = s.records.Insert(ctx, tx, owner, input)
		if err != nil || created {
			return err
		}
		// A separate READ COMMITTED statement sees the competing insert.
		if err := lookup(tx, owner); err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		return nil
	}
	if err := s.users.WithRecordSave(ctx, actor, validate, save); err != nil {
		return model.PracticeSession{}, false, err
	}
	return row, created, nil
}

func (s *PracticeSessionService) Detail(ctx context.Context, actor, id uuid.UUID) (model.PracticeSession, error) {
	var row model.PracticeSession
	if actor == uuid.Nil {
		return row, ErrMissingActor
	}
	if !validSessionID(id) {
		return row, ErrInvalidSession
	}
	err := s.users.transaction(ctx, actor, func(tx *gorm.DB) error {
		var found bool
		var err error
		row, found, err = s.records.Find(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return model.PracticeSession{}, err
	}
	return row, nil
}
