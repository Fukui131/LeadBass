package handler

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Statistics interface {
	Summary(context.Context, uuid.UUID, string, time.Time) (service.Summary, error)
	PracticeTime(context.Context, uuid.UUID, service.PracticeTimeQuery, time.Time) (service.PracticeTime, error)
}
type StatisticsHandler struct{ Service Statistics }

func statisticsQuery(r *http.Request, period bool) (service.PracticeTimeQuery, bool) {
	var q service.PracticeTimeQuery
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || r.ContentLength > 0 || r.Body != nil && !emptyBody(r.Body) {
		return q, false
	}
	for key, v := range params {
		if len(v) != 1 || v[0] == "" || !period && key != "timezone" {
			return q, false
		}
		switch key {
		case "timezone":
			q.Timezone = v[0]
		case "from":
			q.From = v[0]
		case "to":
			q.To = v[0]
		case "unit":
			q.Unit = v[0]
		case "practice_menu_id":
			q.Menu = v[0]
		default:
			return q, false
		}
	}
	return q, !period || q.From != "" && q.To != ""
}

func (h StatisticsHandler) Summary(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	q, ok := statisticsQuery(c.Request, false)
	if !ok {
		invalid(c)
		return
	}
	out, err := h.Service.Summary(c.Request.Context(), actor, q.Timezone, time.Now())
	if err != nil {
		businessError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h StatisticsHandler) PracticeTime(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	q, ok := statisticsQuery(c.Request, true)
	if !ok {
		invalid(c)
		return
	}
	out, err := h.Service.PracticeTime(c.Request.Context(), actor, q, time.Now())
	if err != nil {
		businessError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
