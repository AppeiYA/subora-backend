package usecase

import (
	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	identityout "github.com/AppeiYA/subora-backend/internal/identity/ports/out"
)

// newTokenResponse maps a freshly issued access token (JWT) and opaque refresh
// token to the API response shape.
func newTokenResponse(access *identityout.AccessToken, refreshToken string) *identityin.TokenResponse {
	return &identityin.TokenResponse{
		AccessToken:  access.Value,
		RefreshToken: refreshToken,
	}
}
