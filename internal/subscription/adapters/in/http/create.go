package subscriptionhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func (h *Handler) create(c *gin.Context) {
	userID, ok := authcontext.GetUserID(c)
	if !ok {
		response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
		return
	}

	var req createSubscriptionRequest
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

	subscription, err := h.portIn.CreateSubscription.Execute(c.Request.Context(), subscriptionin.CreateSubscriptionRequest{
		UserID:          userID,
		Name:            req.Name,
		AmountMinor:     req.AmountMinor,
		Currency:        req.Currency,
		BillingCycle:    req.BillingCycle,
		NextBillingDate: req.NextBillingDate,
		IsTrial:         req.IsTrial,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, "subscription created", http.StatusCreated, toJSON(*subscription))
}
