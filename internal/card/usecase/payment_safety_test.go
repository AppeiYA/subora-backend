package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/fake"
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/logger"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

// txTracker counts open WithinTransaction scopes so tests can prove provider
// calls never happen while a database transaction is open.
type txTracker struct {
	mu     sync.Mutex
	active int
}

func (t *txTracker) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	t.mu.Lock()
	t.active++
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.active--
		t.mu.Unlock()
	}()
	return fn(ctx)
}

func (t *txTracker) isActive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.active > 0
}

// safetyCards clones rows on read and write so a failed Update never mutates
// the stored row (matching Postgres behavior).
type safetyCards struct {
	mu             sync.Mutex
	rows           map[string]*domain.VirtualCard
	getByIDErr     error
	nilOnGet       bool
	ignoreUserID   bool
	updateErr      error
	failUpdateAt   int
	saveCalls      int
	updateCalls    int
	byProviderGets int
}

func newSafetyCards() *safetyCards {
	return &safetyCards{rows: map[string]*domain.VirtualCard{}}
}

func (r *safetyCards) Save(ctx context.Context, card *domain.VirtualCard) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saveCalls++
	r.rows[card.ID()] = cloneRetrievalCard(card)
	return nil
}

func (r *safetyCards) Update(ctx context.Context, card *domain.VirtualCard) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updateCalls++
	if r.failUpdateAt > 0 && r.updateCalls == r.failUpdateAt {
		if r.updateErr != nil {
			return r.updateErr
		}
		return cardout.ErrCardSyncFailed
	}
	stored, ok := r.rows[card.ID()]
	if !ok || stored.UserID() != card.UserID() {
		return domain.ErrCardNotFound
	}
	r.rows[card.ID()] = cloneRetrievalCard(card)
	return nil
}

func (r *safetyCards) GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.getByIDErr != nil {
		return nil, r.getByIDErr
	}
	if r.nilOnGet {
		return nil, nil
	}
	card, ok := r.rows[id]
	if !ok || (!r.ignoreUserID && card.UserID() != userID) {
		return nil, domain.ErrCardNotFound
	}
	return cloneRetrievalCard(card), nil
}

func (r *safetyCards) GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byProviderGets++
	for _, card := range r.rows {
		if card.ProviderCardID() == providerCardID {
			return cloneRetrievalCard(card), nil
		}
	}
	return nil, domain.ErrCardNotFound
}

func (r *safetyCards) ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*domain.VirtualCard
	for _, card := range r.rows {
		if card.UserID() == userID {
			out = append(out, cloneRetrievalCard(card))
		}
	}
	return out, nil
}

func (r *safetyCards) storedByProviderID(t *testing.T, providerCardID string) *domain.VirtualCard {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, card := range r.rows {
		if card.ProviderCardID() == providerCardID {
			return cloneRetrievalCard(card)
		}
	}
	t.Fatalf("stored card for provider id %s not found", providerCardID)
	return nil
}

func (r *safetyCards) onlyCard(t *testing.T) *domain.VirtualCard {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.rows) != 1 {
		t.Fatalf("stored cards = %d, want 1", len(r.rows))
	}
	for _, card := range r.rows {
		return cloneRetrievalCard(card)
	}
	return nil
}

type safetyOrders struct {
	mu          sync.Mutex
	rows        map[string]*domain.CardOrder
	updateCalls int
}

func newSafetyOrders() *safetyOrders {
	return &safetyOrders{rows: map[string]*domain.CardOrder{}}
}

func cloneSafetyOrder(o *domain.CardOrder) *domain.CardOrder {
	if o == nil {
		return nil
	}
	var cardID *string
	if o.CardID() != nil {
		id := *o.CardID()
		cardID = &id
	}
	out, err := domain.ReconstituteCardOrder(
		o.ID(), o.UserID(), o.ProviderPaymentID(), o.Purpose(), o.AmountMinor(),
		o.Status(), o.IdempotencyKey(), cardID, o.CreatedAt(), o.UpdatedAt(),
	)
	if err != nil {
		panic(err)
	}
	return out
}

func (r *safetyOrders) Save(ctx context.Context, order *domain.CardOrder) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[order.ID()] = cloneSafetyOrder(order)
	return nil
}

func (r *safetyOrders) Update(ctx context.Context, order *domain.CardOrder) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updateCalls++
	if _, ok := r.rows[order.ID()]; !ok {
		return domain.ErrOrderNotFound
	}
	r.rows[order.ID()] = cloneSafetyOrder(order)
	return nil
}

func (r *safetyOrders) GetByID(ctx context.Context, userID, id string) (*domain.CardOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	order, ok := r.rows[id]
	if !ok || order.UserID() != userID {
		return nil, domain.ErrOrderNotFound
	}
	return cloneSafetyOrder(order), nil
}

func (r *safetyOrders) GetByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.CardOrder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, order := range r.rows {
		if order.ProviderPaymentID() == providerPaymentID {
			return cloneSafetyOrder(order), nil
		}
	}
	return nil, domain.ErrOrderNotFound
}

func (r *safetyOrders) onlyOrder(t *testing.T) *domain.CardOrder {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.rows) != 1 {
		t.Fatalf("stored orders = %d, want 1", len(r.rows))
	}
	for _, order := range r.rows {
		return cloneSafetyOrder(order)
	}
	return nil
}

type paymentSafetyProvider struct {
	cardout.CardProvider
	base *fake.CardProvider
	tx   *txTracker

	mu              sync.Mutex
	createPaymentFn func(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error)
	getPaymentFn    func(ctx context.Context, id string) (*cardout.ProviderPayment, error)
	getCardFn       func(ctx context.Context, id string) (*cardout.ProviderCard, error)
	freezeFn        func(ctx context.Context, id, key string) error

	createKeys    []string
	createCardIDs []string
	freezeKeys    []string
	getCardCalls  int
	callsInTx     int
}

func (p *paymentSafetyProvider) track() {
	if p.tx != nil && p.tx.isActive() {
		p.callsInTx++
	}
}

func (p *paymentSafetyProvider) CreatePayment(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
	p.mu.Lock()
	p.track()
	p.createKeys = append(p.createKeys, req.IdempotencyKey)
	p.createCardIDs = append(p.createCardIDs, req.ProviderCardID)
	fn := p.createPaymentFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	if p.base == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return p.base.CreatePayment(ctx, req)
}

func (p *paymentSafetyProvider) GetPayment(ctx context.Context, id string) (*cardout.ProviderPayment, error) {
	p.mu.Lock()
	p.track()
	fn := p.getPaymentFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	if p.base == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return p.base.GetPayment(ctx, id)
}

func (p *paymentSafetyProvider) Freeze(ctx context.Context, id, key string) error {
	p.mu.Lock()
	p.track()
	p.freezeKeys = append(p.freezeKeys, key)
	fn := p.freezeFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, id, key)
	}
	if p.base == nil {
		return cardout.ErrProviderUnavailable
	}
	return p.base.Freeze(ctx, id, key)
}

func (p *paymentSafetyProvider) GetCard(ctx context.Context, id string) (*cardout.ProviderCard, error) {
	p.mu.Lock()
	p.track()
	p.getCardCalls++
	fn := p.getCardFn
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	if p.base == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return p.base.GetCard(ctx, id)
}

func (p *paymentSafetyProvider) snapshot() (createKeys []string, freezeKeys []string, getCardCalls, callsInTx int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.createKeys...), append([]string(nil), p.freezeKeys...), p.getCardCalls, p.callsInTx
}

type safetyEnv struct {
	base        *fake.CardProvider
	provider    *paymentSafetyProvider
	cards       *safetyCards
	orders      *safetyOrders
	events      *memEvents
	tx          *txTracker
	payments    *PaymentService
	createOrder *CreateOrderUsecase
	getOrder    *GetOrderUsecase
	payOrder    *PayOrderUsecase
	webhook     *ProcessWebhookUsecase
}

func newSafetyEnv() *safetyEnv {
	base := fake.NewCardProvider()
	tx := &txTracker{}
	cards := newSafetyCards()
	orders := newSafetyOrders()
	events := newMemEvents()
	provider := &paymentSafetyProvider{base: base, tx: tx}
	gen := &seqGen{}
	payments := NewPaymentService(provider, cards, orders, gen, tx)

	return &safetyEnv{
		base:        base,
		provider:    provider,
		cards:       cards,
		orders:      orders,
		events:      events,
		tx:          tx,
		payments:    payments,
		createOrder: NewCreateOrderUsecase(provider, cards, orders, gen, tx),
		getOrder:    NewGetOrderUsecase(provider, cards, orders, payments),
		payOrder:    NewPayOrderUsecase(provider, orders, base, payments),
		webhook:     NewProcessWebhookUsecase(provider, orders, payments, events, testWebhookSecret, false),
	}
}

func TestEnsureProviderPaymentNilOrEmptyPaymentIsSafeAndRetryable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		fn   func() (*cardout.ProviderPayment, error)
	}{
		{"nil payment with nil error", func() (*cardout.ProviderPayment, error) { return nil, nil }},
		{"empty provider payment id", func() (*cardout.ProviderPayment, error) {
			return &cardout.ProviderPayment{Status: "waiting"}, nil
		}},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newSafetyEnv()
			ctx := context.Background()

			// Also exercise ensureProviderPayment directly to prove no nil deref occurs there.
			directOrder, err := domain.NewCardOrder("cord_direct", "usr-1", domain.PurposeCard, 1000, "idem-direct")
			if err != nil {
				t.Fatal(err)
			}
			e.provider.mu.Lock()
			e.provider.createPaymentFn = func(context.Context, cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
				return tc.fn()
			}
			e.provider.mu.Unlock()
			if _, err := ensureProviderPayment(ctx, e.provider, e.orders, e.cards, directOrder); !errors.Is(err, cardout.ErrProviderUnavailable) {
				t.Fatalf("direct ensureProviderPayment error = %v, want ErrProviderUnavailable", err)
			} else {
				assertUsecaseSafeError(t, err, cardout.ErrProviderUnavailable, http.StatusServiceUnavailable, "card provider unavailable")
			}
			if _, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000}); err == nil {
				t.Fatal("CreateOrder must fail when provider payment is nil or has no id")
			} else {
				assertUsecaseSafeError(t, err, cardout.ErrProviderUnavailable, http.StatusServiceUnavailable, "card provider unavailable")
			}

			saved := e.orders.onlyOrder(t)
			if saved.Status() != domain.OrderPending || saved.ProviderPaymentID() != "" || saved.IdempotencyKey() == "" {
				t.Fatalf("order after invalid provider payment = %+v, want pending without payment id and with idempotency key", saved)
			}
			key0 := saved.IdempotencyKey()
			e.orders.mu.Lock()
			orderUpdatesAfterCreate := e.orders.updateCalls
			e.orders.mu.Unlock()
			if orderUpdatesAfterCreate != 0 {
				t.Fatalf("orders.Update called %d times, want 0 (must not persist bogus provider payment id)", orderUpdatesAfterCreate)
			}

			// Retry via GetOrder with the provider now healthy: must reuse idempotency key.
			e.provider.mu.Lock()
			e.provider.createPaymentFn = nil // delegate to fake provider
			e.provider.mu.Unlock()

			status, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: saved.ID()})
			if err != nil {
				t.Fatalf("GetOrder retry: %v", err)
			}
			if status.Status != "waiting" {
				t.Fatalf("GetOrder status = %q, want waiting", status.Status)
			}
			createKeys, _, _, callsInTx := e.provider.snapshot()
			if len(createKeys) != 3 || createKeys[1] != key0 || createKeys[2] != key0 {
				t.Fatalf("create idempotency keys = %v, want direct key then %q twice", createKeys, key0)
			}
			if callsInTx != 0 {
				t.Fatalf("provider called %d times inside DB transaction", callsInTx)
			}
			after := e.orders.onlyOrder(t)
			if after.ProviderPaymentID() == "" || after.IdempotencyKey() != key0 || after.Status() != domain.OrderWaiting {
				t.Fatalf("order after retry = %+v", after)
			}
		})
	}
}

func TestEnsureProviderPaymentTopUpCardSafety(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	newTopUpOrder := func(t *testing.T) *domain.CardOrder {
		order, err := domain.NewCardOrder("cord_top", "usr-1", domain.PurposeTopup, 500, "idem-top")
		if err != nil {
			t.Fatal(err)
		}
		if err := order.SetCardID("vcard_top"); err != nil {
			t.Fatal(err)
		}
		return order
	}

	t.Run("nil card from repository in ensureProviderPayment returns safe error without calling provider", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		order := newTopUpOrder(t)
		if err := e.orders.Save(ctx, order); err != nil {
			t.Fatal(err)
		}
		e.cards.nilOnGet = true

		_, err := ensureProviderPayment(ctx, e.provider, e.orders, e.cards, order)
		assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, http.StatusInternalServerError, "internal server error")
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 0 {
			t.Fatalf("provider CreatePayment called %d times for missing card", len(createKeys))
		}
	})

	t.Run("GetOrder retry on existing top-up order with nil card does not panic", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		order := newTopUpOrder(t)
		if err := e.orders.Save(ctx, order); err != nil {
			t.Fatal(err)
		}
		e.cards.nilOnGet = true

		_, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: order.ID()})
		assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, http.StatusInternalServerError, "internal server error")
		saved := e.orders.onlyOrder(t)
		if saved.ProviderPaymentID() != "" || saved.Status() != domain.OrderPending || saved.IdempotencyKey() != "idem-top" {
			t.Fatalf("top-up order mutated after failed card lookup: %+v", saved)
		}
	})

	t.Run("CreateOrder top-up with nil card from repository does not panic or save order", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		e.cards.nilOnGet = true

		_, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", CardID: "vcard_top", AmountMinor: 500})
		assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, http.StatusInternalServerError, "internal server error")
		if len(e.orders.rows) != 0 {
			t.Fatalf("orphan top-up orders saved: %d", len(e.orders.rows))
		}
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 0 {
			t.Fatal("provider must not be called for nil card")
		}
	})

	t.Run("raw DB lookup error on top-up is mapped to safe sentinel", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		e.cards.getByIDErr = errors.New("pq: connection refused password=supersecret_pw canary")

		_, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", CardID: "vcard_top", AmountMinor: 500})
		assertUsecaseSafeError(t, err, cardout.ErrCardLookupFailed, http.StatusInternalServerError, "internal server error")
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 0 {
			t.Fatal("provider must not be called on DB lookup failure")
		}
	})

	t.Run("top-up never uses another users card provider id", func(t *testing.T) {
		t.Parallel()
		otherCard := newRetrievalCard(t, "vcard_top", "usr-other", "pp_card_secret_other", domain.StatusFrozen, "4242")
		e := newSafetyEnv()
		if err := e.cards.Save(ctx, otherCard); err != nil {
			t.Fatal(err)
		}
		e.cards.ignoreUserID = true // simulate broken adapter ignoring SQL user filter
		order := newTopUpOrder(t)

		_, err := ensureProviderPayment(ctx, e.provider, e.orders, e.cards, order)
		assertUsecaseSafeError(t, err, domain.ErrCardNotFound, http.StatusNotFound, "card not found")
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 0 {
			t.Fatal("provider must not be called with another user's card")
		}
	})

	t.Run("top-up with valid card passes its provider card id", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		owned := newRetrievalCard(t, "vcard_top", "usr-1", "pp_card_owned", domain.StatusFrozen, "4242")
		if err := e.cards.Save(ctx, owned); err != nil {
			t.Fatal(err)
		}
		order := newTopUpOrder(t)
		if err := e.orders.Save(ctx, order); err != nil {
			t.Fatal(err)
		}
		e.provider.createPaymentFn = func(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
			return &cardout.ProviderPayment{ProviderPaymentID: "pp_topup_pay", Status: "waiting"}, nil
		}
		payment, err := ensureProviderPayment(ctx, e.provider, e.orders, e.cards, order)
		if err != nil || payment.ProviderPaymentID != "pp_topup_pay" {
			t.Fatalf("payment = %+v, err = %v", payment, err)
		}
		e.provider.mu.Lock()
		gotCardID := e.provider.createCardIDs[0]
		e.provider.mu.Unlock()
		if gotCardID != "pp_card_owned" {
			t.Fatalf("top-up CreatePayment ProviderCardID = %q, want pp_card_owned", gotCardID)
		}
	})
}

func TestCompleteOrderStoresLast4AtIssuance(t *testing.T) {
	t.Parallel()

	paths := []struct {
		name string
		run  func(t *testing.T, e *safetyEnv, ctx context.Context, orderID string) string
	}{
		{
			name: "sandbox PayOrder",
			run: func(t *testing.T, e *safetyEnv, ctx context.Context, orderID string) string {
				t.Helper()
				paid, err := e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: orderID})
				if err != nil {
					t.Fatalf("PayOrder: %v", err)
				}
				if paid.CardID == nil {
					t.Fatal("PayOrder returned nil CardID")
				}
				return *paid.CardID
			},
		},
		{
			name: "GetOrder reconciliation",
			run: func(t *testing.T, e *safetyEnv, ctx context.Context, orderID string) string {
				t.Helper()
				order, err := e.orders.GetByID(ctx, "usr-1", orderID)
				if err != nil {
					t.Fatal(err)
				}
				if err := e.base.PayPayment(ctx, order.ProviderPaymentID(), "sandbox-pay-direct"); err != nil {
					t.Fatal(err)
				}
				res, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: orderID})
				if err != nil {
					t.Fatalf("GetOrder: %v", err)
				}
				if res.CardID == nil {
					t.Fatal("GetOrder returned nil CardID")
				}
				return *res.CardID
			},
		},
		{
			name: "payment.completed webhook",
			run: func(t *testing.T, e *safetyEnv, ctx context.Context, orderID string) string {
				t.Helper()
				order, err := e.orders.GetByID(ctx, "usr-1", orderID)
				if err != nil {
					t.Fatal(err)
				}
				ppID := order.ProviderPaymentID()
				if err := e.base.PayPayment(ctx, ppID, "sandbox-pay-direct"); err != nil {
					t.Fatal(err)
				}
				body := webhookBody(t, "evt_issue_last4", "payment.completed", map[string]any{
					"payment": map[string]any{"id": ppID},
				}, false)
				if err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: body, Signature: sign(testWebhookSecret, body)}); err != nil {
					t.Fatalf("webhook Execute: %v", err)
				}
				if !e.events.processed["evt_issue_last4"] {
					t.Fatal("webhook event not marked processed")
				}
				updated, err := e.orders.GetByID(ctx, "usr-1", orderID)
				if err != nil || updated.CardID() == nil {
					t.Fatalf("order after webhook = %+v, err = %v", updated, err)
				}
				return *updated.CardID()
			},
		},
	}

	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			t.Parallel()
			e := newSafetyEnv()
			ctx := context.Background()
			created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
			if err != nil {
				t.Fatalf("CreateOrder: %v", err)
			}

			cardID := path.run(t, e, ctx, created.ID)
			stored, err := e.cards.GetByID(ctx, "usr-1", cardID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.Status() != domain.StatusFrozen || stored.Last4() != "4242" {
				t.Fatalf("stored card immediately after issuance = status %q last4 %q, want frozen 4242", stored.Status(), stored.Last4())
			}
			_, freezeKeys, getCardCalls, callsInTx := e.provider.snapshot()
			if len(freezeKeys) != 1 {
				t.Fatalf("freeze calls = %v, want 1", freezeKeys)
			}
			if getCardCalls != 1 {
				t.Fatalf("provider GetCard calls during issuance = %d, want 1 (no retrieval usecase involved)", getCardCalls)
			}
			if callsInTx != 0 {
				t.Fatalf("provider called %d times inside DB transaction", callsInTx)
			}
		})
	}
}

func TestCompleteOrderBackfillsLast4ForAlreadyFrozenCard(t *testing.T) {
	t.Parallel()
	e := newSafetyEnv()
	ctx := context.Background()

	created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatal(err)
	}
	order, _ := e.orders.GetByID(ctx, "usr-1", created.ID)
	if err := e.base.PayPayment(ctx, order.ProviderPaymentID(), "sandbox-pay-direct"); err != nil {
		t.Fatal(err)
	}
	providerPayment, err := e.base.GetPayment(ctx, order.ProviderPaymentID())
	if err != nil {
		t.Fatal(err)
	}

	// Pre-seed the legacy row: already frozen locally, but last4 was never stored.
	legacy := newRetrievalCard(t, "vcard_legacy", "usr-1", providerPayment.ProviderCardID, domain.StatusFrozen, "")
	if err := e.cards.Save(ctx, legacy); err != nil {
		t.Fatal(err)
	}

	res, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: order.ID()})
	if err != nil {
		t.Fatalf("GetOrder backfill: %v", err)
	}
	if res.CardID == nil || *res.CardID != "vcard_legacy" {
		t.Fatalf("res.CardID = %v, want existing vcard_legacy", res.CardID)
	}
	stored := e.cards.onlyCard(t)
	if stored.Status() != domain.StatusFrozen || stored.Last4() != "4242" {
		t.Fatalf("backfilled card = %q / %q, want frozen / 4242", stored.Status(), stored.Last4())
	}
	_, freezeKeys, getCardCalls, callsInTx := e.provider.snapshot()
	if len(freezeKeys) != 0 {
		t.Fatalf("already frozen card was frozen again: %v", freezeKeys)
	}
	if callsInTx != 0 {
		t.Fatal("provider called inside transaction")
	}

	// Once last4 is known locally, polling the completed order must not call
	// provider GetCard again.
	if _, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: order.ID()}); err != nil {
		t.Fatalf("second GetOrder: %v", err)
	}
	if _, _, afterGetCardCalls, _ := e.provider.snapshot(); afterGetCardCalls != getCardCalls {
		t.Fatalf("GetCard called again after last4 already stored: before=%d after=%d", getCardCalls, afterGetCardCalls)
	}
}

func TestCompleteOrderLast4SyncFailuresAreSafeAndRetryable(t *testing.T) {
	t.Parallel()

	t.Run("provider GetCard fails with sensitive custom error after freeze", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		ctx := context.Background()
		created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
		if err != nil {
			t.Fatal(err)
		}

		e.provider.getCardFn = func(context.Context, string) (*cardout.ProviderCard, error) {
			return nil, customerrors.NewCustomError("upstream body with vbd_test_secret_key and pan 4242424242424242", http.StatusInternalServerError)
		}
		_, err = e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: created.ID})
		assertUsecaseSafeError(t, err, cardout.ErrProviderUnavailable, http.StatusServiceUnavailable, "card provider unavailable")

		stored := e.cards.onlyCard(t)
		if stored.Status() != domain.StatusFrozen || stored.Last4() != "" {
			t.Fatalf("card after failed last4 sync = %q / %q, want frozen / empty last4", stored.Status(), stored.Last4())
		}
		savedOrder := e.orders.onlyOrder(t)
		if savedOrder.Status() != domain.OrderCompleted || savedOrder.CardID() == nil {
			t.Fatalf("order must remain completed with card id: %+v", savedOrder)
		}
		_, freezeKeys, _, _ := e.provider.snapshot()
		if len(freezeKeys) != 1 {
			t.Fatalf("freeze keys after first attempt = %v, want 1", freezeKeys)
		}

		// Webhook redelivery / GetOrder retry recovers without a second freeze.
		e.provider.mu.Lock()
		e.provider.getCardFn = nil
		e.provider.mu.Unlock()
		res, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: created.ID})
		if err != nil {
			t.Fatalf("GetOrder retry: %v", err)
		}
		if res.Status != "completed" {
			t.Fatalf("retried order status = %q, want completed", res.Status)
		}
		stored = e.cards.onlyCard(t)
		if stored.Last4() != "4242" || stored.Status() != domain.StatusFrozen {
			t.Fatalf("card after retry = %q / %q, want frozen / 4242", stored.Status(), stored.Last4())
		}
		_, freezeKeys, _, callsInTx := e.provider.snapshot()
		if len(freezeKeys) != 1 {
			t.Fatalf("freeze keys after retry = %v, want still 1", freezeKeys)
		}
		if callsInTx != 0 {
			t.Fatal("provider called inside transaction")
		}
	})

	t.Run("DB write failure during last4 sync returns ErrCardSyncFailed and recovers on retry", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		ctx := context.Background()
		created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
		if err != nil {
			t.Fatal(err)
		}

		// Update #1 persists frozen in post-freeze tx; Update #2 is refreshCard last4.
		e.cards.failUpdateAt = 2
		e.cards.updateErr = errors.New("pq: serialization failure secret_db_detail")
		_, err = e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: created.ID})
		assertUsecaseSafeError(t, err, cardout.ErrCardSyncFailed, http.StatusInternalServerError, "internal server error")

		stored := e.cards.onlyCard(t)
		if stored.Status() != domain.StatusFrozen || stored.Last4() != "" {
			t.Fatalf("stored card after failed last4 write = %q / %q, want frozen / empty", stored.Status(), stored.Last4())
		}

		e.cards.failUpdateAt = 0
		if _, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: created.ID}); err != nil {
			t.Fatalf("GetOrder retry after DB recovery: %v", err)
		}
		stored = e.cards.onlyCard(t)
		if stored.Last4() != "4242" {
			t.Fatalf("last4 after retry = %q, want 4242", stored.Last4())
		}
		_, freezeKeys, _, _ := e.provider.snapshot()
		if len(freezeKeys) != 1 {
			t.Fatalf("freeze keys = %v, want 1", freezeKeys)
		}
	})

	t.Run("terminal card skips refresh and freeze", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		ctx := context.Background()
		created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
		if err != nil {
			t.Fatal(err)
		}
		order, _ := e.orders.GetByID(ctx, "usr-1", created.ID)
		if err := e.base.PayPayment(ctx, order.ProviderPaymentID(), "sandbox-pay-direct"); err != nil {
			t.Fatal(err)
		}
		providerPayment, _ := e.base.GetPayment(ctx, order.ProviderPaymentID())
		failed := newRetrievalCard(t, "vcard_failed", "usr-1", providerPayment.ProviderCardID, domain.StatusFailed, "")
		if err := e.cards.Save(ctx, failed); err != nil {
			t.Fatal(err)
		}

		if err := e.payments.ApplyPayment(ctx, order, providerPayment); err != nil {
			t.Fatalf("ApplyPayment on terminal card: %v", err)
		}
		_, freezeKeys, getCardCalls, _ := e.provider.snapshot()
		if len(freezeKeys) != 0 || getCardCalls != 0 {
			t.Fatalf("terminal card triggered provider calls: freeze=%v getCard=%d", freezeKeys, getCardCalls)
		}
		if got := e.cards.onlyCard(t).Status(); got != domain.StatusFailed {
			t.Fatalf("terminal card status changed to %q", got)
		}
	})

	t.Run("top-up completion never calls GetCard and succeeds during GetCard outage", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		ctx := context.Background()
		owned := newRetrievalCard(t, "vcard_top", "usr-1", "pp_top_card", domain.StatusFrozen, "4242")
		if err := e.cards.Save(ctx, owned); err != nil {
			t.Fatal(err)
		}
		order, err := domain.NewCardOrder("cord_top", "usr-1", domain.PurposeTopup, 500, "idem-top")
		if err != nil {
			t.Fatal(err)
		}
		if err := order.SetCardID("vcard_top"); err != nil {
			t.Fatal(err)
		}
		if err := order.SetProviderPaymentID("pp_topup_1"); err != nil {
			t.Fatal(err)
		}
		if err := e.orders.Save(ctx, order); err != nil {
			t.Fatal(err)
		}
		e.provider.getCardFn = func(context.Context, string) (*cardout.ProviderCard, error) {
			return nil, errors.New("provider unreachable secret")
		}

		err = e.payments.ApplyPayment(ctx, order, &cardout.ProviderPayment{
			ProviderPaymentID: "pp_topup_1",
			Status:            "completed",
			ProviderCardID:    "pp_top_card",
		})
		if err != nil {
			t.Fatalf("top-up ApplyPayment must not depend on GetCard: %v", err)
		}
		_, _, getCardCalls, _ := e.provider.snapshot()
		if getCardCalls != 0 {
			t.Fatalf("top-up completion called GetCard %d times", getCardCalls)
		}
	})
}

func TestCompleteOrderActivationPendingKeepsFrozenAndBackfillsLater(t *testing.T) {
	t.Parallel()
	e := newSafetyEnv()
	ctx := context.Background()

	created, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatal(err)
	}
	order, _ := e.orders.GetByID(ctx, "usr-1", created.ID)
	if err := e.base.PayPayment(ctx, order.ProviderPaymentID(), "sandbox-pay-direct"); err != nil {
		t.Fatal(err)
	}
	providerPayment, _ := e.base.GetPayment(ctx, order.ProviderPaymentID())
	providerCardID := providerPayment.ProviderCardID

	// Provider has frozen the card API-wise, but GetCard reports activation_pending
	// (normalized to pending) and omits last4 until switch-on completes.
	frozenOnProvider := false
	e.provider.getCardFn = func(context.Context, string) (*cardout.ProviderCard, error) {
		if !frozenOnProvider {
			return &cardout.ProviderCard{
				ProviderCardID: providerCardID,
				Status:         "pending",
				Last4:          "",
			}, nil
		}
		return &cardout.ProviderCard{
			ProviderCardID: providerCardID,
			Status:         "frozen",
			Last4:          "4242",
		}, nil
	}

	// PayOrder still succeeds: missing last4 during activation_pending is expected.
	// Freeze block also marks local status frozen.
	if _, err := e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: created.ID}); err != nil {
		t.Fatalf("PayOrder during activation_pending: %v", err)
	}
	stored := e.cards.onlyCard(t)
	if stored.Status() != domain.StatusFrozen || stored.Last4() != "" {
		t.Fatalf("card during activation_pending = %q / %q, want frozen / empty last4", stored.Status(), stored.Last4())
	}

	// Once switch-on finishes and provider exposes last4, a completed-order retry
	// (or normal card retrieval) backfills it while keeping status frozen.
	frozenOnProvider = true
	if _, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: created.ID}); err != nil {
		t.Fatalf("GetOrder after activation: %v", err)
	}
	stored = e.cards.onlyCard(t)
	if stored.Status() != domain.StatusFrozen || stored.Last4() != "4242" {
		t.Fatalf("card after activation = %q / %q, want frozen / 4242", stored.Status(), stored.Last4())
	}
	_, freezeKeys, _, callsInTx := e.provider.snapshot()
	if len(freezeKeys) != 1 {
		t.Fatalf("freeze keys = %v, want 1", freezeKeys)
	}
	if callsInTx != 0 {
		t.Fatal("provider called inside transaction")
	}
}

func TestOrderEndpointsNeverLeakProviderOrStorageErrors(t *testing.T) {
	t.Parallel()

	const (
		rawDBSecret = "pq: password=supersecret_pw pan=4242424242424242 api_key=vbd_test_canary"
	)

	buildRouter := func(t *testing.T, logBuf *syncBuffer, prov cardout.CardProvider, cards cardout.CardRepository, orders cardout.CardOrderRepository) *gin.Engine {
		t.Helper()
		gin.SetMode(gin.TestMode)
		r := gin.New()
		log := slog.New(logger.NewMaskingHandler(slog.NewTextHandler(logBuf, nil)))
		r.Use(logger.GinLogger(log), logger.GinRecovery(log))
		r.Use(func(c *gin.Context) {
			if uid := c.GetHeader("X-Test-User"); uid != "" {
				authcontext.SetUser(c, uid)
			}
		})

		gen := &seqGen{}
		tx := &txTracker{}
		payments := NewPaymentService(prov, cards, orders, gen, tx)
		createUC := NewCreateOrderUsecase(prov, cards, orders, gen, tx)
		getUC := NewGetOrderUsecase(prov, cards, orders, payments)

		r.POST("/api/v1/cards/orders", func(c *gin.Context) {
			uid, ok := authcontext.GetUserID(c)
			if !ok {
				response.Error(c, "unauthorized", http.StatusUnauthorized, nil)
				return
			}
			var req struct {
				AmountMinor int64  `json:"amount_minor"`
				CardID      string `json:"card_id"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.Error(c, "invalid body", http.StatusBadRequest, nil)
				return
			}
			out, err := createUC.Execute(c.Request.Context(), cardin.CreateOrderRequest{UserID: uid, AmountMinor: req.AmountMinor, CardID: req.CardID})
			if err != nil {
				response.ErrorFrom(c, err)
				return
			}
			response.Success(c, "card order created", http.StatusCreated, out)
		})
		r.GET("/api/v1/cards/orders/:id", func(c *gin.Context) {
			uid, ok := authcontext.GetUserID(c)
			if !ok {
				response.Error(c, "unauthorized", http.StatusUnauthorized, nil)
				return
			}
			out, err := getUC.Execute(c.Request.Context(), cardin.GetOrderRequest{UserID: uid, OrderID: c.Param("id")})
			if err != nil {
				response.ErrorFrom(c, err)
				return
			}
			response.Success(c, "card order retrieved", http.StatusOK, out)
		})
		return r
	}

	doReq := func(r *gin.Engine, method, path, body string) (int, string) {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User", "usr-1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	t.Run("nil payment returns clean 503 envelope then GET retry succeeds with same key", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		var logBuf syncBuffer
		secretMode := true
		e.provider.createPaymentFn = func(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
			if secretMode {
				return nil, nil
			}
			return e.base.CreatePayment(ctx, req)
		}
		r := buildRouter(t, &logBuf, e.provider, e.cards, e.orders)

		code, raw := doReq(r, http.MethodPost, "/api/v1/cards/orders", `{"amount_minor":1000}`)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("POST /cards/orders status = %d, want 503; body = %s", code, raw)
		}
		var resp envelopeLike
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Success || resp.Message != "card provider unavailable" {
			t.Fatalf("503 envelope = %+v", resp)
		}

		saved := e.orders.onlyOrder(t)
		secretMode = false
		code, raw = doReq(r, http.MethodGet, "/api/v1/cards/orders/"+saved.ID(), "")
		if code != http.StatusOK {
			t.Fatalf("GET retry status = %d, want 200; body = %s", code, raw)
		}
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 2 || createKeys[0] != saved.IdempotencyKey() || createKeys[1] != saved.IdempotencyKey() {
			t.Fatalf("idempotency keys over HTTP = %v, want saved key %q twice", createKeys, saved.IdempotencyKey())
		}
		if strings.Contains(logBuf.String(), "panic recovered") {
			t.Fatalf("handler panicked:\n%s", logBuf.String())
		}
	})

	t.Run("raw DB error from provider CreatePayment never leaks SQL or secrets", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		var logBuf syncBuffer
		e.provider.createPaymentFn = func(context.Context, cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
			return nil, errors.New(rawDBSecret)
		}
		r := buildRouter(t, &logBuf, e.provider, e.cards, e.orders)

		code, raw := doReq(r, http.MethodPost, "/api/v1/cards/orders", `{"amount_minor":1000}`)
		if code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500; body = %s", code, raw)
		}
		for _, forbidden := range []string{"pq:", "password", "supersecret_pw", "4242424242424242", "vbd_test_canary"} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("response leaked %q: %s", forbidden, raw)
			}
		}
		var resp envelopeLike
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Success || resp.Message != "internal server error" {
			t.Fatalf("500 envelope = %+v", resp)
		}
	})

	t.Run("top-up DB failure and nil card return generic 500 without SQL leak over HTTP", func(t *testing.T) {
		t.Parallel()
		e := newSafetyEnv()
		var logBuf syncBuffer
		e.cards.getByIDErr = errors.New(rawDBSecret)
		r := buildRouter(t, &logBuf, e.provider, e.cards, e.orders)

		code, raw := doReq(r, http.MethodPost, "/api/v1/cards/orders", `{"amount_minor":500,"card_id":"vcard_top"}`)
		if code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500; body = %s", code, raw)
		}
		var resp envelopeLike
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Success || resp.Message != "internal server error" {
			t.Fatalf("top-up DB failure envelope = %+v", resp)
		}
		for _, forbidden := range []string{"pq:", "supersecret_pw", "4242424242424242", "vbd_test_canary"} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("top-up response leaked %q: %s", forbidden, raw)
			}
		}

		// Now simulate nil card with nil error on a pre-existing top-up order retry.
		e.cards.getByIDErr = nil
		e.cards.nilOnGet = true
		topOrder, err := domain.NewCardOrder("cord_top_http", "usr-1", domain.PurposeTopup, 500, "idem-top-http")
		if err != nil {
			t.Fatal(err)
		}
		if err := topOrder.SetCardID("vcard_top"); err != nil {
			t.Fatal(err)
		}
		if err := e.orders.Save(context.Background(), topOrder); err != nil {
			t.Fatal(err)
		}
		code, raw = doReq(r, http.MethodGet, "/api/v1/cards/orders/cord_top_http", "")
		if code != http.StatusInternalServerError {
			t.Fatalf("nil card retry status = %d, want 500; body = %s", code, raw)
		}
		if strings.Contains(logBuf.String(), "panic recovered") {
			t.Fatalf("top-up handler panicked:\n%s", logBuf.String())
		}
		createKeys, _, _, _ := e.provider.snapshot()
		if len(createKeys) != 0 {
			t.Fatalf("provider CreatePayment called despite invalid top-up card: %v", createKeys)
		}
	})
}

type envelopeLike struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}
