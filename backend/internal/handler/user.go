package handler

import (
	"net/http"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/gin-gonic/gin"
)

func Me(c *gin.Context) {
	c.JSON(http.StatusOK, auth.CurrentUser(c))
}
