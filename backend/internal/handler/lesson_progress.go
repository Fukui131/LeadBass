package handler

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/model"
	"github.com/Fukui131/LeadBass/backend/internal/strictjson"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type LessonProgress interface {
	List(context.Context, uuid.UUID) ([]model.LessonProgress, error)
	Complete(context.Context, uuid.UUID, int32) (model.LessonProgress, bool, error)
}

type ProgressHandler struct{ Service LessonProgress }

type progressItem struct {
	LessonID    int32     `json:"lesson_id"`
	CompletedAt time.Time `json:"completed_at"`
}

type progressList struct {
	Items []progressItem `json:"items"`
}

func progressDTO(row model.LessonProgress) progressItem {
	return progressItem{LessonID: row.LessonID, CompletedAt: row.CompletedAt.UTC()}
}

func (h ProgressHandler) List(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	r := c.Request
	if r.URL.RawQuery != "" || r.ContentLength > 0 || (r.Body != nil && !emptyBody(r.Body)) {
		invalid(c)
		return
	}
	rows, err := h.Service.List(r.Context(), actor)
	if err != nil {
		businessError(c, err)
		return
	}
	items := make([]progressItem, len(rows))
	for i, row := range rows {
		items[i] = progressDTO(row)
	}
	c.JSON(http.StatusOK, progressList{Items: items})
}

func emptyBody(body io.Reader) bool {
	data, err := io.ReadAll(io.LimitReader(body, 1))
	return err == nil && len(data) == 0
}

func (h ProgressHandler) Complete(c *gin.Context) {
	actor, err := auth.CurrentUserID(c)
	if err != nil {
		businessError(c, err)
		return
	}
	lesson, err := strconv.ParseUint(c.Param("lessonId"), 10, 31)
	if err != nil || lesson == 0 || c.Request.URL.RawQuery != "" || !validCompletion(c) {
		invalid(c)
		return
	}
	row, created, err := h.Service.Complete(c.Request.Context(), actor, int32(lesson))
	if err != nil {
		businessError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, progressDTO(row))
}

// Only one completed field with the boolean value true is valid.
func validCompletion(c *gin.Context) bool {
	var completed bool
	return jsonBody(c, 1024, map[string]any{"completed": &completed}) && completed
}

func jsonBody(c *gin.Context, limit int64, fields map[string]any) bool {
	r := c.Request
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, r.Body, limit))
	return err == nil && strictjson.Object(data, fields)
}
