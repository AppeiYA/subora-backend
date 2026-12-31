package identityhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

func (h *Handler) getMe(c *gin.Context) {
	userID, ok := GetUserID(c)
	if !ok {
		response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
		return
	}

	user, err := h.identityPortIn.GetMeUsecase.Execute(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, "user retrieved", http.StatusOK, ToJSON(user))
}
