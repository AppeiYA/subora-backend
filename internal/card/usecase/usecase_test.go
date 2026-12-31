package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/fake"
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

const testWebhookSecret = "whsec_test_unit"

type seqGen struct{ n int }

func (g *seqGen) GenerateID(prefix string) (string, error) {
	g.n++
	return fmt.Sprintf("%s-%d", prefix, g.n), nil
}

type passTx struct{}

func (passTx) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type memCards struct {
	items map[string]*domain.VirtualCard
}

func newMemCards() *memCards { return &memCards{items: map[string]*domain.VirtualCard{}} }

func (m *memCards) Save(ctx context.Context, card *domain.VirtualCard) error {
	m.items[card.ID()] = card
	return nil
}

func (m *memCards) Update(ctx context.Context, card *domain.VirtualCard) error {
	if _, ok := m.items[card.ID()]; !ok {
		return domain.ErrCardNotFound
	}
	m.items[card.ID()] = card
	return nil
}

func (m *memCards) GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error) {
	card, ok := m.items[id]
	if !ok || card.UserID() != userID {
		return nil, domain.ErrCardNotFound
	}
	return card, nil
}

func (m *memCards) GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error) {
	for _, card := range m.items {
		if card.ProviderCardID() == providerCardID {
			return card, nil
		}
	}
	return nil, domain.ErrCardNotFound
}

func (m *memCards) ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error) {
	var out []*domain.VirtualCard
	for _, card := range m.items {
		if card.UserID() == userID {
			out = append(out, card)
		}
	}
	return out, nil
}

type memOrders struct {
	items map[string]*domain.CardOrder
}

func newMemOrders() *memOrders { return &memOrders{items: map[string]*domain.CardOrder{}} }

func (m *memOrders) Save(ctx context.Context, order *domain.CardOrder) error {
	m.items[order.ID()] = order
	return nil
}

func (m *memOrders) Update(ctx context.Context, order *domain.CardOrder) error {
	if _, ok := m.items[order.ID()]; !ok {
		return domain.ErrOrderNotFound
	}
	m.items[order.ID()] = order
	return nil
}

func (m *memOrders) GetByID(ctx context.Context, userID, id string) (*domain.CardOrder, error) {
	order, ok := m.items[id]
	if !ok || order.UserID() != userID {
		return nil, domain.ErrOrderNotFound
	}
	return order, nil
}

func (m *memOrders) GetByProviderPaymentID(ctx context.Context, providerPaymentID string) (*domain.CardOrder, error) {
	for _, order := range m.items {
		if order.ProviderPaymentID() == providerPaymentID {
			return order, nil
		}
	}
	return nil, domain.ErrOrderNotFound
}

type memEvents struct {
	processed map[string]bool
}

func newMemEvents() *memEvents { return &memEvents{processed: map[string]bool{}} }

func (m *memEvents) Claim(ctx context.Context, provider, providerEventID string) (bool, error) {
	if done, ok := m.processed[providerEventID]; ok {
		return done, nil
	}
	m.processed[providerEventID] = false
	return false, nil
}

func (m *memEvents) MarkProcessed(ctx context.Context, provider, providerEventID string) error {
	m.processed[providerEventID] = true
	return nil
}

type countingProvider struct {
	cardout.CardProvider
	mu         sync.Mutex
	createKeys []string
	freezeKeys []string
	failCreate bool
	failFreeze bool
}

func (p *countingProvider) CreatePayment(ctx context.Context, req cardout.CreatePaymentRequest) (*cardout.ProviderPayment, error) {
	p.mu.Lock()
	p.createKeys = append(p.createKeys, req.IdempotencyKey)
	fail := p.failCreate
	p.mu.Unlock()
	if fail {
		return nil, cardout.ErrProviderTimeout
	}
	return p.CardProvider.CreatePayment(ctx, req)
}

func (p *countingProvider) Freeze(ctx context.Context, providerCardID, idempotencyKey string) error {
	p.mu.Lock()
	p.freezeKeys = append(p.freezeKeys, idempotencyKey)
	fail := p.failFreeze
	p.mu.Unlock()
	if fail {
		return cardout.ErrProviderTimeout
	}
	return p.CardProvider.Freeze(ctx, providerCardID, idempotencyKey)
}

type testEnv struct {
	base     *fake.CardProvider
	provider *countingProvider
	cards    *memCards
	orders   *memOrders
	events   *memEvents

	createOrder *CreateOrderUsecase
	getOrder    *GetOrderUsecase
	payOrder    *PayOrderUsecase
	getPricing  *GetPricingUsecase
	listCards   *ListCardsUsecase
	getCard     *GetCardUsecase
	freezeCard  *FreezeCardUsecase
	unfreeze    *UnfreezeCardUsecase
	reveal      *RevealCardUsecase
	listCodes   *ListCodesUsecase
	listTx      *ListTransactionsUsecase
	sandboxTx   *SandboxTransactionUsecase
	webhook     *ProcessWebhookUsecase
}

func newTestEnv() *testEnv {
	base := fake.NewCardProvider()
	provider := &countingProvider{CardProvider: base}
	cards := newMemCards()
	orders := newMemOrders()
	events := newMemEvents()
	gen := &seqGen{}
	tx := passTx{}
	payments := NewPaymentService(provider, cards, orders, gen, tx)

	return &testEnv{
		base:        base,
		provider:    provider,
		cards:       cards,
		orders:      orders,
		events:      events,
		createOrder: NewCreateOrderUsecase(provider, cards, orders, gen, tx),
		getOrder:    NewGetOrderUsecase(provider, cards, orders, payments),
		payOrder:    NewPayOrderUsecase(provider, orders, base, payments),
		getPricing:  NewGetPricingUsecase(provider),
		listCards:   NewListCardsUsecase(provider, cards),
		getCard:     NewGetCardUsecase(provider, cards),
		freezeCard:  NewFreezeCardUsecase(provider, cards),
		unfreeze:    NewUnfreezeCardUsecase(provider, cards),
		reveal:      NewRevealCardUsecase(provider, cards),
		listCodes:   NewListCodesUsecase(provider, cards),
		listTx:      NewListTransactionsUsecase(provider, cards),
		sandboxTx:   NewSandboxTransactionUsecase(base, cards, gen),
		webhook:     NewProcessWebhookUsecase(provider, orders, payments, events, testWebhookSecret, false),
	}
}

func createFrozenCard(t *testing.T, e *testEnv, userID string) (orderID, cardID string) {
	t.Helper()
	ctx := context.Background()
	order, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: userID, AmountMinor: 1000})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	paid, err := e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: userID, OrderID: order.ID})
	if err != nil {
		t.Fatalf("PayOrder: %v", err)
	}
	if paid.CardID == nil {
		t.Fatal("PayOrder returned no card id")
	}
	return order.ID, *paid.CardID
}

func TestOrderPayAndCardLifecycle(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	resp, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if !strings.HasPrefix(resp.ID, "cord-") || resp.Status != "waiting" {
		t.Errorf("order response = %+v", resp)
	}
	if resp.CheckoutURL == "" || resp.PayAddress == "" || resp.ExpiresAt == "" {
		t.Errorf("payment details missing: %+v", resp)
	}
	if resp.PayAmount != "20.53" || resp.PayAmountMinor != 2053 {
		t.Errorf("pay amount = %q / %d, want 20.53 / 2053", resp.PayAmount, resp.PayAmountMinor)
	}
	if resp.CardID != nil {
		t.Errorf("new card order must not have a card id yet: %v", *resp.CardID)
	}

	order, err := e.orders.GetByID(ctx, "usr-1", resp.ID)
	if err != nil {
		t.Fatalf("order not saved: %v", err)
	}
	if order.IdempotencyKey() == "" || order.ProviderPaymentID() == "" || order.Purpose() != domain.PurposeCard {
		t.Errorf("saved order = %+v", order)
	}

	paid, err := e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: resp.ID})
	if err != nil {
		t.Fatalf("PayOrder: %v", err)
	}
	if paid.Status != "completed" || paid.CardID == nil {
		t.Fatalf("paid order = %+v, want completed with card", paid)
	}
	card, err := e.cards.GetByID(ctx, "usr-1", *paid.CardID)
	if err != nil {
		t.Fatalf("card not created: %v", err)
	}
	if card.Status() != domain.StatusFrozen || card.UserID() != "usr-1" {
		t.Errorf("card = %+v, want frozen owner usr-1", card)
	}
	providerCard, err := e.base.GetCard(ctx, card.ProviderCardID())
	if err != nil {
		t.Fatalf("provider GetCard: %v", err)
	}
	if providerCard.Status != "frozen" || !providerCard.Frozen {
		t.Errorf("provider card = %+v, want frozen", providerCard)
	}

	cardResp, err := e.getCard.Execute(ctx, cardin.GetCardRequest{UserID: "usr-1", CardID: card.ID()})
	if err != nil {
		t.Fatalf("GetCard: %v", err)
	}
	if cardResp.Status != "frozen" || cardResp.Last4 != "4242" || cardResp.BalanceMinor != 1000 {
		t.Errorf("card response = %+v", cardResp)
	}

	// Another user cannot read, reveal, freeze or unfreeze the card.
	if _, err := e.getCard.Execute(ctx, cardin.GetCardRequest{UserID: "usr-2", CardID: card.ID()}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user GetCard error = %v, want ErrCardNotFound", err)
	}
	if _, err := e.reveal.Execute(ctx, cardin.RevealCardRequest{UserID: "usr-2", CardID: card.ID()}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user Reveal error = %v, want ErrCardNotFound", err)
	}
	if _, err := e.freezeCard.Execute(ctx, cardin.GetCardRequest{UserID: "usr-2", CardID: card.ID()}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user Freeze error = %v, want ErrCardNotFound", err)
	}
	if _, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-2", CardID: card.ID(), AmountMinor: 500}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user top-up error = %v, want ErrCardNotFound", err)
	}

	revealed, err := e.reveal.Execute(ctx, cardin.RevealCardRequest{UserID: "usr-1", CardID: card.ID()})
	if err != nil {
		t.Fatalf("Reveal: %v", err)
	}
	if revealed.Number != "4242424242424242" || revealed.CVV != "123" || revealed.Expiry != "12/29" {
		t.Errorf("revealed = %+v", revealed)
	}

	cards, err := e.listCards.Execute(ctx, cardin.ListCardsRequest{UserID: "usr-1"})
	if err != nil {
		t.Fatalf("ListCards: %v", err)
	}
	if len(cards) != 1 || cards[0].ID != card.ID() || cards[0].BalanceMinor != 1000 {
		t.Errorf("cards = %+v", cards)
	}
	if other, err := e.listCards.Execute(ctx, cardin.ListCardsRequest{UserID: "usr-2"}); err != nil || len(other) != 0 {
		t.Errorf("other user cards = %+v, err = %v, want empty", other, err)
	}

	pricing, err := e.getPricing.Execute(ctx)
	if err != nil {
		t.Fatalf("GetPricing: %v", err)
	}
	if pricing.OnlineCard.CardIssueMinor != 1005 || pricing.OnlineCard.TopupMinMinor != 500 {
		t.Errorf("pricing = %+v", pricing.OnlineCard)
	}
}

func TestTopUpOrderAddsBalance(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	_, cardID := createFrozenCard(t, e, "usr-1")
	order, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", CardID: cardID, AmountMinor: 500})
	if err != nil {
		t.Fatalf("top-up CreateOrder: %v", err)
	}
	if order.Status != "waiting" || order.CardID == nil || *order.CardID != cardID {
		t.Fatalf("top-up order = %+v", order)
	}
	saved, _ := e.orders.GetByID(ctx, "usr-1", order.ID)
	if saved.Purpose() != domain.PurposeTopup {
		t.Errorf("purpose = %q, want topup", saved.Purpose())
	}

	paid, err := e.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: order.ID})
	if err != nil {
		t.Fatalf("top-up PayOrder: %v", err)
	}
	if paid.Status != "completed" {
		t.Errorf("top-up status = %q, want completed", paid.Status)
	}
	card, err := e.getCard.Execute(ctx, cardin.GetCardRequest{UserID: "usr-1", CardID: cardID})
	if err != nil {
		t.Fatalf("GetCard: %v", err)
	}
	if card.BalanceMinor != 1500 {
		t.Errorf("balance = %d, want 1500", card.BalanceMinor)
	}
}

func TestFreezeUnfreezeAndSandboxTransaction(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	_, cardID := createFrozenCard(t, e, "usr-1")

	// A frozen card declines an approved sandbox transaction.
	tx, err := e.sandboxTx.Execute(ctx, cardin.SandboxTransactionInput{
		UserID: "usr-1", CardID: cardID, AmountMinor: 1000, Merchant: "AMAZON", Outcome: "approved",
	})
	if err != nil {
		t.Fatalf("sandbox transaction: %v", err)
	}
	if tx.Status != "declined" || tx.DeclineReason == nil {
		t.Errorf("frozen transaction = %+v, want declined", tx)
	}
	if _, err := e.sandboxTx.Execute(ctx, cardin.SandboxTransactionInput{
		UserID: "usr-2", CardID: cardID, AmountMinor: 1000, Outcome: "approved",
	}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user sandbox transaction error = %v, want ErrCardNotFound", err)
	}

	unfrozen, err := e.unfreeze.Execute(ctx, cardin.GetCardRequest{UserID: "usr-1", CardID: cardID})
	if err != nil {
		t.Fatalf("Unfreeze: %v", err)
	}
	if unfrozen.Status != "active" {
		t.Errorf("unfrozen status = %q, want active", unfrozen.Status)
	}
	providerCard, _ := e.base.GetCard(ctx, e.cards.items[cardID].ProviderCardID())
	if providerCard.Status != "active" || providerCard.Frozen {
		t.Errorf("provider card = %+v, want active", providerCard)
	}

	tx, err = e.sandboxTx.Execute(ctx, cardin.SandboxTransactionInput{
		UserID: "usr-1", CardID: cardID, AmountMinor: 1000, Merchant: "AMAZON", Outcome: "approved",
	})
	if err != nil {
		t.Fatalf("sandbox transaction active: %v", err)
	}
	if tx.Status != "success" {
		t.Errorf("active transaction = %+v, want success", tx)
	}

	frozen, err := e.freezeCard.Execute(ctx, cardin.GetCardRequest{UserID: "usr-1", CardID: cardID})
	if err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	if frozen.Status != "frozen" {
		t.Errorf("frozen status = %q, want frozen", frozen.Status)
	}
	transactions, err := e.listTx.Execute(ctx, cardin.ListTransactionsRequest{UserID: "usr-1", CardID: cardID})
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(transactions) != 2 {
		t.Fatalf("transactions = %+v, want 2", transactions)
	}
	for _, item := range transactions {
		if item.AmountMinor != -1000 {
			t.Errorf("transaction amount = %d, want -1000", item.AmountMinor)
		}
	}
	if _, err := e.listTx.Execute(ctx, cardin.ListTransactionsRequest{UserID: "usr-2", CardID: cardID}); !errors.Is(err, domain.ErrCardNotFound) {
		t.Errorf("other user transactions error = %v, want ErrCardNotFound", err)
	}
	codes, err := e.listCodes.Execute(ctx, cardin.ListCodesRequest{UserID: "usr-1", CardID: cardID})
	if err != nil || codes.Codes == nil {
		t.Errorf("ListCodes = %+v, err = %v", codes, err)
	}
}

func TestProviderTimeoutAndRetryReusesIdempotencyKey(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	// The first CreatePayment times out. The order and its key stay saved.
	e.provider.failCreate = true
	if _, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000}); !errors.Is(err, cardout.ErrProviderTimeout) {
		t.Fatalf("CreateOrder error = %v, want ErrProviderTimeout", err)
	}
	if len(e.orders.items) != 1 {
		t.Fatalf("saved orders = %d, want 1", len(e.orders.items))
	}
	var order *domain.CardOrder
	for _, item := range e.orders.items {
		order = item
	}
	if order.Status() != domain.OrderPending || order.ProviderPaymentID() != "" || order.IdempotencyKey() == "" {
		t.Fatalf("order after timeout = %+v", order)
	}

	// GET order retries with the same saved key.
	e.provider.failCreate = false
	status, err := e.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: order.ID()})
	if err != nil {
		t.Fatalf("GetOrder retry: %v", err)
	}
	if status.Status != "waiting" {
		t.Errorf("order status after retry = %q, want waiting", status.Status)
	}
	if len(e.provider.createKeys) != 2 || e.provider.createKeys[0] != e.provider.createKeys[1] {
		t.Errorf("idempotency keys = %v, want the same key twice", e.provider.createKeys)
	}

	// A timeout during the freeze after issue leaves the card pending, and a
	// retry freezes it with the same key.
	e2 := newTestEnv()
	e2.provider.failFreeze = true
	created, err := e2.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if _, err := e2.payOrder.Execute(ctx, cardin.PayOrderRequest{UserID: "usr-1", OrderID: created.ID}); !errors.Is(err, cardout.ErrProviderTimeout) {
		t.Fatalf("PayOrder error = %v, want ErrProviderTimeout", err)
	}
	if len(e2.cards.items) != 1 {
		t.Fatalf("cards after freeze timeout = %d, want 1", len(e2.cards.items))
	}
	var pending *domain.VirtualCard
	for _, item := range e2.cards.items {
		pending = item
	}
	if pending.Status() != domain.StatusPending {
		t.Errorf("card status after failed freeze = %q, want pending", pending.Status())
	}

	e2.provider.failFreeze = false
	if _, err := e2.getOrder.Execute(ctx, cardin.GetOrderRequest{UserID: "usr-1", OrderID: created.ID}); err != nil {
		t.Fatalf("GetOrder retry after freeze timeout: %v", err)
	}
	if pending.Status() != domain.StatusFrozen {
		t.Errorf("card status after retry = %q, want frozen", pending.Status())
	}
	if len(e2.provider.freezeKeys) != 2 || e2.provider.freezeKeys[0] != e2.provider.freezeKeys[1] {
		t.Errorf("freeze keys = %v, want the same key twice", e2.provider.freezeKeys)
	}
}

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func webhookBody(t *testing.T, id, typ string, data any, livemode bool) []byte {
	t.Helper()
	payload := map[string]any{
		"id":         id,
		"type":       typ,
		"livemode":   livemode,
		"created_at": "2027-01-01T00:00:00Z",
		"data":       data,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook body: %v", err)
	}
	return body
}

func TestWebhookSignatureDedupAndFreezeAfterIssue(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	order, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	saved, _ := e.orders.GetByID(ctx, "usr-1", order.ID)
	// Simulate the provider side of the sandbox payment, then deliver the webhook.
	if err := e.base.PayPayment(ctx, saved.ProviderPaymentID(), "sandbox-pay"); err != nil {
		t.Fatalf("fake PayPayment: %v", err)
	}

	body := webhookBody(t, "evt_1", "payment.completed", map[string]any{
		"payment": map[string]any{"id": saved.ProviderPaymentID()},
	}, false)

	// Bad signature is rejected before parsing or claiming the event.
	badErr := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: body, Signature: "deadbeef"})
	if !errors.Is(badErr, ErrInvalidWebhookSignature) {
		t.Fatalf("bad signature error = %v, want ErrInvalidWebhookSignature", badErr)
	}
	if len(e.events.processed) != 0 {
		t.Fatalf("bad signature must not claim the event")
	}

	// Valid signature creates our card record, then freezes the card.
	if err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: body, Signature: sign(testWebhookSecret, body)}); err != nil {
		t.Fatalf("webhook Execute: %v", err)
	}
	saved, _ = e.orders.GetByID(ctx, "usr-1", order.ID)
	if saved.Status() != domain.OrderCompleted || saved.CardID() == nil {
		t.Fatalf("order after webhook = %+v", saved)
	}
	card, err := e.cards.GetByID(ctx, "usr-1", *saved.CardID())
	if err != nil {
		t.Fatalf("card after webhook: %v", err)
	}
	if card.Status() != domain.StatusFrozen {
		t.Errorf("card status = %q, want frozen", card.Status())
	}
	providerCard, _ := e.base.GetCard(ctx, card.ProviderCardID())
	if providerCard.Status != "frozen" {
		t.Errorf("provider card status = %q, want frozen", providerCard.Status)
	}
	if !e.events.processed["evt_1"] {
		t.Error("event was not marked processed")
	}
	if len(e.provider.freezeKeys) != 1 {
		t.Fatalf("freeze calls = %d, want 1", len(e.provider.freezeKeys))
	}

	// The same event again is skipped and does not create a second card or
	// freeze the card again.
	if err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: body, Signature: sign(testWebhookSecret, body)}); err != nil {
		t.Fatalf("repeated webhook Execute: %v", err)
	}
	if len(e.cards.items) != 1 {
		t.Errorf("cards after repeated event = %d, want 1", len(e.cards.items))
	}
	if len(e.provider.freezeKeys) != 1 {
		t.Errorf("freeze calls after repeated event = %d, want 1", len(e.provider.freezeKeys))
	}

	// A live key rejects livemode:false events.
	liveWebhook := NewProcessWebhookUsecase(e.provider, e.orders, e.paymentsForTest(t), e.events, testWebhookSecret, true)
	liveBody := webhookBody(t, "evt_live", "payment.completed", map[string]any{
		"payment": map[string]any{"id": saved.ProviderPaymentID()},
	}, false)
	if err := liveWebhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: liveBody, Signature: sign(testWebhookSecret, liveBody)}); !errors.Is(err, ErrLiveWebhookRequired) {
		t.Fatalf("live-mode webhook error = %v, want ErrLiveWebhookRequired", err)
	}

	// payment.failed updates the order.
	order2, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 1000})
	if err != nil {
		t.Fatalf("CreateOrder 2: %v", err)
	}
	saved2, _ := e.orders.GetByID(ctx, "usr-1", order2.ID)
	failedBody := webhookBody(t, "evt_failed", "payment.failed", map[string]any{
		"payment": map[string]any{"id": saved2.ProviderPaymentID()},
	}, false)
	if err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: failedBody, Signature: sign(testWebhookSecret, failedBody)}); err != nil {
		t.Fatalf("payment.failed webhook: %v", err)
	}
	saved2, _ = e.orders.GetByID(ctx, "usr-1", order2.ID)
	if saved2.Status() != domain.OrderFailed {
		t.Errorf("order status after payment.failed = %q, want failed", saved2.Status())
	}

	// card.failed marks our card failed.
	cardFailedBody := webhookBody(t, "evt_card_failed", "card.failed", map[string]any{
		"card_id": providerCard.ProviderCardID,
	}, false)
	if err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: cardFailedBody, Signature: sign(testWebhookSecret, cardFailedBody)}); err != nil {
		t.Fatalf("card.failed webhook: %v", err)
	}
	card, _ = e.cards.GetByID(ctx, "usr-1", card.ID())
	if card.Status() != domain.StatusFailed {
		t.Errorf("card status after card.failed = %q, want failed", card.Status())
	}
}

func (e *testEnv) paymentsForTest(t *testing.T) *PaymentService {
	t.Helper()
	return NewPaymentService(e.provider, e.cards, e.orders, &seqGen{}, passTx{})
}

func TestValidationFailures(t *testing.T) {
	t.Parallel()
	e := newTestEnv()
	ctx := context.Background()

	if _, err := e.createOrder.Execute(ctx, cardin.CreateOrderRequest{UserID: "usr-1", AmountMinor: 0}); err == nil {
		t.Error("expected error for zero amount")
	}
	var customErr *customerrors.CustomError
	err := e.webhook.Execute(ctx, cardin.ProcessWebhookRequest{RawBody: []byte("not json"), Signature: sign(testWebhookSecret, []byte("not json"))})
	if !errors.As(err, &customErr) || customErr.Code != 400 {
		t.Errorf("malformed webhook error = %v, want 400", err)
	}
	if _, err := e.sandboxTx.Execute(ctx, cardin.SandboxTransactionInput{UserID: "usr-1", CardID: "vcard-x", AmountMinor: 100, Outcome: "maybe"}); err == nil {
		t.Error("expected error for bad sandbox outcome")
	}
}
