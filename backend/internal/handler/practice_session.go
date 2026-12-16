package handler

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PracticeSessions interface {
	Save(context.Context, uuid.UUID, model.PracticeSession, time.Time) (model.PracticeSession, bool, error)
	List(context.Context, uuid.UUID, service.SessionQuery) (service.SessionPage, error)
	Detail(context.Context, uuid.UUID, uuid.UUID) (model.PracticeSession, error)
}

type PracticeHandler struct{ Service PracticeSessions }
type sessionInput struct {
	ID       string `json:"id"`
	Menu     string `json:"practice_menu_id"`
	BPM      int32  `json:"bpm"`
	Duration int32  `json:"duration_seconds"`
	Status   string `json:"status"`
	Start    string `json:"started_at"`
	End      string `json:"ended_at"`
}

type sessionItem struct {
	sessionInput
	CreatedAt time.Time `json:"created_at"`
}

type sessionList struct {
	Items      []sessionItem `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

func sessionDTO(row model.PracticeSession) sessionItem {
	return sessionItem{sessionInput: sessionInput{
		ID: row.ID.String(), Menu: row.PracticeMenuID, BPM: row.BPM, Duration: row.DurationSeconds, Status: row.Status,
		Start: row.StartedAt.UTC().Format(time.RFC3339Nano), End: row.EndedAt.UTC().Format(time.RFC3339Nano),
	}, CreatedAt: row.CreatedAt.UTC()}
}

func parseSession(c *gin.Context) (model.PracticeSession, error) {
	var row model.PracticeSession
	var in sessionInput
	if c.Request.URL.RawQuery != "" || !jsonBody(c, 4096, map[string]any{
		"id": &in.ID, "practice_menu_id": &in.Menu, "bpm": &in.BPM, "duration_seconds": &in.Duration, "status": &in.Status, "started_at": &in.Start, "ended_at": &in.End,
	}) {
		return row, service.ErrInvalidSession
	}
	var err error
	row.ID, err = service.ParseSessionID(in.ID)
	if err != nil {
		return row, err
	}
	row.StartedAt, err = service.ParseMoment(in.Start)
	if err != nil {
		return row, err
	}
	row.EndedAt, err = service.ParseMoment(in.End)
	row.PracticeMenuID, row.BPM, row.DurationSeconds, row.Status = in.Menu, in.BPM, in.Duration, in.Status
	return row, err
}

func (h PracticeHandler) Save(c *gin.Context) {
	received := time.Now()
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	input, err := parseSession(c)
	if err != nil {
		invalid(c)
		return
	}
	row, created, err := h.Service.Save(c.Request.Context(), actor, input, received)
	if err != nil {
		businessError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, sessionDTO(row))
}

func parseSessionQuery(raw string) (service.SessionQuery, error) {
	q := service.SessionQuery{Limit: 20}
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, service.ErrInvalidSession
	}
	for k, values := range params {
		if len(values) != 1 || values[0] == "" {
			return q, service.ErrInvalidSession
		}
		switch k {
		case "practice_menu_id":
			q.Menu = values[0]
		case "cursor":
			q.Cursor = values[0]
		case "limit":
			n, err := strconv.ParseUint(values[0], 10, 8)
			if err != nil || n < 1 || n > 100 {
				return q, service.ErrInvalidSession
			}
			q.Limit = int(n)
		default:
			return q, service.ErrInvalidSession
		}
	}
	return q, nil
}

func (h PracticeHandler) List(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	q, err := parseSessionQuery(c.Request.URL.RawQuery)
	if err != nil || !emptyBody(c.Request.Body) {
		invalid(c)
		return
	}
	page, err := h.Service.List(c.Request.Context(), actor, q)
	if err != nil {
		businessError(c, err)
		return
	}
	items := make([]sessionItem, len(page.Items))
	for i, row := range page.Items {
		items[i] = sessionDTO(row)
	}
	c.JSON(http.StatusOK, sessionList{Items: items, NextCursor: page.NextCursor})
}

func (h PracticeHandler) Detail(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	id, err := service.ParseSessionID(c.Param("sessionId"))
	if err != nil || c.Request.URL.RawQuery != "" || !emptyBody(c.Request.Body) {
		invalid(c)
		return
	}
	row, err := h.Service.Detail(c.Request.Context(), actor, id)
	if err != nil {
		businessError(c, err)
		return
	}
	c.JSON(http.StatusOK, sessionDTO(row))
}
