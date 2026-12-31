package subscriptionhttp

import (
	"github.com/gin-gonic/gin"

	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

type Handler struct {
	portIn *subscriptionin.PortIn
}

func NewHandler(portIn *subscriptionin.PortIn) *Handler {
	return &Handler{
		portIn: portIn,
	}
}

func (h *Handler) Register(router *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	subscriptions := router.Group("/subscriptions", authMiddleware)
	subscriptions.GET("", h.list)
	subscriptions.POST("", h.create)
	subscriptions.PUT("/:id/card", h.assignCard)
}
