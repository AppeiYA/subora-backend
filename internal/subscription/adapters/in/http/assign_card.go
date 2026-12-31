package subscriptionhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func (h *Handler) assignCard(c *gin.Context) {
	userID, ok := authcontext.GetUserID(c)
	if !ok {
		response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
		return
	}

	var req assignCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ErrorWithDetails(
			c,
			"VALIDATION_ERROR",
			"validation failed",
			http.StatusBadRequest,
			response.ValidationErrors(err),
		)
		return
	}

	subscription, err := h.portIn.AssignCard.Execute(c.Request.Context(), subscriptionin.AssignCardRequest{
		UserID:         userID,
		SubscriptionID: c.Param("id"),
		CardID:         req.CardID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, "subscription card updated", http.StatusOK, toJSON(*subscription))
}
