package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/AppeiYA/subora-backend/internal/card"
	cardhttp "github.com/AppeiYA/subora-backend/internal/card/adapters/in/http"
	cardpostgres "github.com/AppeiYA/subora-backend/internal/card/adapters/out/postgres"
	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/vibed"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardusecase "github.com/AppeiYA/subora-backend/internal/card/usecase"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/generator"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/ratelimit"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/redis"
)

// buildCard wires the card use cases, repositories, Vibed client and HTTP
// handlers. The key prefix must match the environment; a missing or wrong key
// stops the app from starting.
func (a *App) buildCard(
	cfg *config.Config,
	baseRepo db.Repository,
	txManager *db.TransactionManager,
	idGen *generator.IDGenerator,
	redisClient *redis.Redis,
) (*card.CardModule, error) {
	if err := validateVibedKey(cfg.App.Env, cfg.Vibed.APIKey); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Vibed.BaseURL) == "" {
		return nil, fmt.Errorf("VIBED_BASE_URL must not be empty")
	}
	if strings.TrimSpace(cfg.Vibed.WebhookSecret) == "" {
		return nil, fmt.Errorf("VIBED_WEBHOOK_SECRET is required but not set")
	}

	timeout := cfg.Vibed.RequestTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := vibed.NewClient(cfg.Vibed.BaseURL, cfg.Vibed.APIKey, timeout)

	cardRepository := cardpostgres.NewCardRepository(baseRepo)
	orderRepository := cardpostgres.NewCardOrderRepository(baseRepo)
	webhookRepository := cardpostgres.NewWebhookEventRepository(baseRepo)

	paymentService := cardusecase.NewPaymentService(client, cardRepository, orderRepository, idGen, txManager)

	getPricing := cardusecase.NewGetPricingUsecase(client)
	createOrder := cardusecase.NewCreateOrderUsecase(client, cardRepository, orderRepository, idGen, txManager)
	getOrder := cardusecase.NewGetOrderUsecase(client, cardRepository, orderRepository, paymentService)
	listCards := cardusecase.NewListCardsUsecase(client, cardRepository)
	getCard := cardusecase.NewGetCardUsecase(client, cardRepository)
	freezeCard := cardusecase.NewFreezeCardUsecase(client, cardRepository)
	unfreezeCard := cardusecase.NewUnfreezeCardUsecase(client, cardRepository)
	revealCard := cardusecase.NewRevealCardUsecase(client, cardRepository)
	listCodes := cardusecase.NewListCodesUsecase(client, cardRepository)
	listTransactions := cardusecase.NewListTransactionsUsecase(client, cardRepository)
	processWebhook := cardusecase.NewProcessWebhookUsecase(
		client,
		orderRepository,
		paymentService,
		webhookRepository,
		cfg.Vibed.WebhookSecret,
		cfg.Vibed.IsLive(),
	)
	payOrder := cardusecase.NewPayOrderUsecase(client, orderRepository, client, paymentService)
	sandboxTx := cardusecase.NewSandboxTransactionUsecase(client, cardRepository, idGen)
	activateCard := cardusecase.NewActivateCardUsecase(client, client, cardRepository)

	portIn := cardin.NewPortIn(
		getPricing,
		createOrder,
		getOrder,
		listCards,
		getCard,
		freezeCard,
		unfreezeCard,
		revealCard,
		listCodes,
		listTransactions,
		processWebhook,
		payOrder,
		sandboxTx,
		activateCard,
	)

	// Sandbox simulation routes exist only when APP_ENV is not production.
	sandboxEnabled := cfg.App.Env != config.ProdEnv
	handler := cardhttp.NewHandler(portIn, sandboxEnabled)
	handler.SetRateLimiter(ratelimit.New(redisClient.Client()), cfg.RateLimit)
	webhookHandler := cardhttp.NewWebhookHandler(processWebhook)

	return card.NewCardModule(portIn, client, client, handler, webhookHandler), nil
}

func validateVibedKey(env config.Environment, key string) error {
	requiredPrefix := config.VibedTestKeyPrefix
	if env == config.ProdEnv {
		requiredPrefix = config.VibedLiveKeyPrefix
	}
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, requiredPrefix) || len(key) == len(requiredPrefix) {
		return fmt.Errorf("VIBED_API_KEY must be a %s key for APP_ENV=%s", requiredPrefix, env)
	}
	return nil
}
