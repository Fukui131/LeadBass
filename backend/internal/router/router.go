package router

import (
	"context"

	"github.com/Fukui131/LeadBass/backend/internal/auth"
	"github.com/Fukui131/LeadBass/backend/internal/handler"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func New(origins []string, ping func(context.Context) error, verifier *auth.Verifier) *gin.Engine {
	engine := gin.New()
	engine.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), gin.Recovery())
	_ = engine.SetTrustedProxies(nil)

	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = origins
	corsConfig.AddAllowHeaders("Authorization")
	engine.Use(cors.New(corsConfig))

	api := engine.Group("/api/v1")
	api.GET("/health", handler.Health)
	api.GET("/ready", handler.Ready(ping))

	users := api.Group("/users", verifier.Required)
	users.GET("/me", handler.Me)
	return engine
}
