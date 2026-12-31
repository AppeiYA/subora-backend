package subscriptionhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func (h *Handler) list(c *gin.Context) {
	userID, ok := authcontext.GetUserID(c)
	if !ok {
		response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
		return
	}

	subscriptions, err := h.portIn.ListSubscriptions.Execute(c.Request.Context(), subscriptionin.ListSubscriptionsRequest{
		UserID: userID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	items := make([]Subscription, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		items = append(items, toJSON(subscription))
	}

	response.Success(c, "subscriptions retrieved", http.StatusOK, items)
}
