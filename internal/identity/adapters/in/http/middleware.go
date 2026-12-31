package identityhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

const (
	UserIDContextKey = authcontext.UserIDKey
	userIDContextKey = UserIDContextKey
)

// GetUserID retrieves the authenticated user's ID from the gin context.
func GetUserID(c *gin.Context) (string, bool) {
	return authcontext.GetUserID(c)
}

type AuthMiddleware struct {
	accessTokens identityout.AccessTokenService
	userRepo     identityout.UsersRepository
}

func NewAuthMiddleware(accessTokens identityout.AccessTokenService, userRepo identityout.UsersRepository) *AuthMiddleware {
	return &AuthMiddleware{
		accessTokens: accessTokens,
		userRepo:     userRepo,
	}
}

// Handle validates the bearer access token, loads the user and stores the
// authenticated user id in the request context.
func (m *AuthMiddleware) Handle() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
			c.Abort()
			return
		}

		model, err := m.accessTokens.ValidateAccessToken(c.Request.Context(), token)
		if err != nil {
			response.ErrorFrom(c, err)
			c.Abort()
			return
		}
		if model == nil || model.ID == "" {
			response.Error(c, "invalid access token", http.StatusUnauthorized, nil)
			c.Abort()
			return
		}

		user, err := m.userRepo.GetUserByID(c.Request.Context(), model.ID)
		if err != nil {
			response.ErrorFrom(c, err)
			c.Abort()
			return
		}
		if user == nil {
			response.Error(c, "authenticated user not found", http.StatusUnauthorized, nil)
			c.Abort()
			return
		}
		if !user.IsActive() {
			response.Error(c, "forbidden: user is inactive", http.StatusForbidden, nil)
			c.Abort()
			return
		}

		authcontext.SetUser(c, model.ID)
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "

	if !strings.HasPrefix(header, prefix) {
		return "", false
	}

	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return "", false
	}

	return token, true
}
