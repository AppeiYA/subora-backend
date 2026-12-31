package cardhttp

import (
	"github.com/gin-gonic/gin"

	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/ratelimit"
)

type Handler struct {
	portIn         *cardin.PortIn
	rateLimiter    *ratelimit.Limiter
	rateLimit      *config.RateLimitConfig
	sandboxEnabled bool
}

func NewHandler(portIn *cardin.PortIn, sandboxEnabled bool) *Handler {
	return &Handler{
		portIn:         portIn,
		sandboxEnabled: sandboxEnabled,
	}
}

func (h *Handler) SetRateLimiter(limiter *ratelimit.Limiter, rateLimit config.RateLimitConfig) {
	h.rateLimiter = limiter
	h.rateLimit = &rateLimit
}

func (h *Handler) Register(router *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	cards := router.Group("/cards", authMiddleware)
	cards.GET("/pricing", h.pricing)
	cards.POST("/orders", h.createOrder)
	cards.GET("/orders/:id", h.getOrder)
	cards.GET("", h.listCards)
	cards.GET("/:id", h.getCard)
	cards.POST("/:id/freeze", h.freeze)
	cards.POST("/:id/unfreeze", h.unfreeze)
	cards.POST("/:id/reveal", h.sensitiveMiddleware("card-reveal"), h.reveal)
	cards.GET("/:id/codes", h.sensitiveMiddleware("card-codes"), h.listCodes)
	cards.GET("/:id/transactions", h.listTransactions)

	// Sandbox simulation routes exist only outside production. They are not
	// registered at all in production, so they answer 404.
	if h.sandboxEnabled {
		dev := router.Group("/dev", authMiddleware)
		dev.POST("/cards/orders/:id/pay", h.devPayOrder)
		dev.POST("/cards/:id/transactions", h.devTransaction)
		dev.POST("/cards/:id/activate", h.devActivate)
	}
}

func (h *Handler) sensitiveMiddleware(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.rateLimiter == nil || h.rateLimit == nil {
			c.Next()
			return
		}
		h.rateLimiter.Middleware(name, h.rateLimit.CardDetailsLimit, h.rateLimit.CardDetailsWindow)(c)
	}
}
