package app

import (
	"github.com/AppeiYA/subora-backend/internal/identity"
	identityhttp "github.com/AppeiYA/subora-backend/internal/identity/adapters/in/http"
	jwtadapter "github.com/AppeiYA/subora-backend/internal/identity/adapters/out/jwt"
	identitypostgres "github.com/AppeiYA/subora-backend/internal/identity/adapters/out/postgres"
	identityredis "github.com/AppeiYA/subora-backend/internal/identity/adapters/out/redis"
	identityin "github.com/AppeiYA/subora-backend/internal/identity/ports/in"
	identityusecase "github.com/AppeiYA/subora-backend/internal/identity/usecase"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/generator"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/hasher"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/ratelimit"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/redis"
)

// buildIdentity wires the identity use cases to their adapters. It is the only
// place that knows the concrete implementations, keeping the inner layers free
// of infrastructure dependencies.
func (a *App) buildIdentity(
	cfg *config.Config,
	baseRepo db.Repository,
	redisClient *redis.Redis,
	accessTokenService *jwtadapter.JWTService,
	idGen *generator.IDGenerator,
) *identity.IdentityModule {
	userRepository := identitypostgres.NewUserRepository(baseRepo)
	refreshSessionRepository := identityredis.NewRefreshSessionRepository(
		redisClient.Client(),
		cfg.JWT.RefreshTokenTTL,
	)
	refreshTokenGenerator := &generator.TokenGenerator{}
	passwordHasher := hasher.NewPasswordHasher()
	authMiddleware := identityhttp.NewAuthMiddleware(accessTokenService, userRepository)

	registerUsecase := identityusecase.NewRegisterUserUsecase(userRepository, passwordHasher, idGen)
	loginUsecase := identityusecase.NewLoginUserUsecase(
		userRepository,
		accessTokenService,
		refreshSessionRepository,
		refreshTokenGenerator,
		passwordHasher,
	)
	refreshUsecase := identityusecase.NewRefreshTokenUsecase(
		accessTokenService,
		refreshSessionRepository,
		refreshTokenGenerator,
		userRepository,
	)
	logoutUsecase := identityusecase.NewLogoutUsecase(
		refreshSessionRepository,
		refreshTokenGenerator,
	)
	getMeUsecase := identityusecase.NewGetMeUsecase(userRepository)

	identityPortIn := identityin.NewIdentityPortIn(
		registerUsecase,
		loginUsecase,
		logoutUsecase,
		getMeUsecase,
		refreshUsecase,
	)

	handler := identityhttp.NewHandler(identityPortIn, authMiddleware)
	handler.SetRateLimiter(ratelimit.New(redisClient.Client()), cfg.RateLimit)

	return identity.NewIdentityModule(identityPortIn, handler, authMiddleware)
}
