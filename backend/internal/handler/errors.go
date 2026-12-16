package handler

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

func invalid(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{"error": "validation_error"})
}

// Never serialize driver messages, auth data or SQL in an API error.
func businessError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidSubject), errors.Is(err, service.ErrMissingActor):
		c.Header("WWW-Authenticate", "Bearer")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	case errors.Is(err, service.ErrInvalidLesson), errors.Is(err, service.ErrInvalidSession), errors.Is(err, service.ErrInvalidStatistics):
		invalid(c)
	case errors.Is(err, service.ErrSessionConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "session_conflict"})
	case errors.Is(err, service.ErrLessonNotFound), errors.Is(err, service.ErrSessionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
	case unavailable(err):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "service_unavailable"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
	}
}

func unavailable(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return strings.HasPrefix(pg.Code, "08") || pg.Code == "53300" || pg.Code == "57014" || pg.Code == "57P01" || pg.Code == "57P03"
	}
	var network net.Error
	var connect *pgconn.ConnectError
	return errors.As(err, &network) || errors.As(err, &connect) || errors.Is(err, driver.ErrBadConn) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
