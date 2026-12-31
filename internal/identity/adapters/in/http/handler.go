package identityhttp

import (
	"time"

	"github.com/gin-gonic/gin"

	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/ratelimit"
)

type Handler struct {
	identityPortIn *identityin.IdentityPortIn
	authMiddleware *AuthMiddleware
	rateLimiter    *ratelimit.Limiter
	rateLimit      *config.RateLimitConfig
}

func NewHandler(identityPortIn *identityin.IdentityPortIn, authMiddleware *AuthMiddleware) *Handler {
	return &Handler{
		identityPortIn: identityPortIn,
		authMiddleware: authMiddleware,
	}
}

func (h *Handler) SetRateLimiter(limiter *ratelimit.Limiter, rateLimit config.RateLimitConfig) {
	h.rateLimiter = limiter
	h.rateLimit = &rateLimit
}

func (h *Handler) Register(router *gin.RouterGroup) {
	auth := router.Group("/auth")
	auth.POST("/register", h.registerMiddleware(), h.register)
	auth.POST("/login", h.loginMiddleware(), h.login)
	auth.POST("/refresh", h.refreshMiddleware(), h.refresh)
	auth.POST("/logout", h.logoutMiddleware(), h.logout)

	auth.GET("/me", h.authMiddleware.Handle(), h.getMe)
}

func (h *Handler) rateLimitMiddleware(name string, limit int, windowFor func(*config.RateLimitConfig) (int, time.Duration)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.rateLimiter == nil || h.rateLimit == nil {
			c.Next()
			return
		}
		max, window := windowFor(h.rateLimit)
		h.rateLimiter.Middleware(name, max, window)(c)
	}
}

func (h *Handler) registerMiddleware() gin.HandlerFunc {
	return h.rateLimitMiddleware("register", 0, func(cfg *config.RateLimitConfig) (int, time.Duration) {
		return cfg.RegisterLimit, cfg.RegisterWindow
	})
}

func (h *Handler) loginMiddleware() gin.HandlerFunc {
	return h.rateLimitMiddleware("login", 0, func(cfg *config.RateLimitConfig) (int, time.Duration) {
		return cfg.LoginLimit, cfg.LoginWindow
	})
}

func (h *Handler) refreshMiddleware() gin.HandlerFunc {
	return h.rateLimitMiddleware("refresh", 0, func(cfg *config.RateLimitConfig) (int, time.Duration) {
		return cfg.RefreshLimit, cfg.RefreshWindow
	})
}

func (h *Handler) logoutMiddleware() gin.HandlerFunc {
	return h.rateLimitMiddleware("logout", 0, func(cfg *config.RateLimitConfig) (int, time.Duration) {
		return cfg.LogoutLimit, cfg.LogoutWindow
	})
}
