package identityhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

func (h *Handler) register(c *gin.Context) {
	var req registerRequest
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

	user, err := h.identityPortIn.RegisterUserUseCase.Execute(c.Request.Context(), identityin.RegisterUserDTO{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, "registration successful", http.StatusCreated, user)
}
