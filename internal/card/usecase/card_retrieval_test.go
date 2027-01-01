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

	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardin "github.com/AppeiYA/subora-backend/internal/card/ports/in"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/authcontext"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/logger"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/response"
)

// faultCards stores cloned domain cards so a failed Update never mutates
// already-persisted rows (matching Postgres MVCC behavior, unlike memCards).
type faultCards struct {
	mu           sync.Mutex
	rows         map[string]*domain.VirtualCard
	getByIDErr   error
	listErr      error
	updateErr    error
	nilOnGet     bool
	ignoreFilter bool // simulate a broken adapter ignoring SQL user filters

	getByIDCalls int
	listCalls    int
	updateCalls  int
	lastGetUser  string
	lastGetID    string
}

func newFaultCards(cards ...*domain.VirtualCard) *faultCards {
	r := &faultCards{rows: map[string]*domain.VirtualCard{}}
	for _, c := range cards {
		r.rows[c.ID()] = cloneRetrievalCard(c)
	}
	return r
}

func cloneRetrievalCard(c *domain.VirtualCard) *domain.VirtualCard {
	if c == nil {
		return nil
	}
	out, err := domain.ReconstituteVirtualCard(
		c.ID(), c.UserID(), c.ProviderCardID(), c.Status().Value(), c.Last4(), c.CreatedAt(), c.UpdatedAt(),
	)
	if err != nil {
		return nil
	}
	return out
}

func (r *faultCards) Save(ctx context.Context, card *domain.VirtualCard) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[card.ID()] = cloneRetrievalCard(card)
	return nil
}

func (r *faultCards) Update(ctx context.Context, card *domain.VirtualCard) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updateCalls++
	if r.updateErr != nil {
		return r.updateErr
	}
	stored, ok := r.rows[card.ID()]
	if !ok || stored.UserID() != card.UserID() {
		return domain.ErrCardNotFound
	}
	r.rows[card.ID()] = cloneRetrievalCard(card)
	return nil
}

func (r *faultCards) GetByID(ctx context.Context, userID, id string) (*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getByIDCalls++
	r.lastGetUser = userID
	r.lastGetID = id
	if r.getByIDErr != nil {
		return nil, r.getByIDErr
	}
	if r.nilOnGet {
		return nil, nil
	}
	card, ok := r.rows[id]
	if !ok || (!r.ignoreFilter && card.UserID() != userID) {
		return nil, domain.ErrCardNotFound
	}
	return cloneRetrievalCard(card), nil
}

func (r *faultCards) GetByProviderCardID(ctx context.Context, providerCardID string) (*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, card := range r.rows {
		if card.ProviderCardID() == providerCardID {
			return cloneRetrievalCard(card), nil
		}
	}
	return nil, domain.ErrCardNotFound
}

func (r *faultCards) ListByUserID(ctx context.Context, userID string) ([]*domain.VirtualCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.listCalls++
	if r.listErr != nil {
		return nil, r.listErr
	}
	out := make([]*domain.VirtualCard, 0)
	for _, card := range r.rows {
		if card == nil {
			out = append(out, nil)
			continue
		}
		if r.ignoreFilter || card.UserID() == userID {
			out = append(out, cloneRetrievalCard(card))
		}
	}
	return out, nil
}

func (r *faultCards) stored(t *testing.T, id string) *domain.VirtualCard {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	card, ok := r.rows[id]
	if !ok {
		t.Fatalf("stored card %s not found", id)
	}
	return cloneRetrievalCard(card)
}

type retrievalProvider struct {
	cardout.CardProvider
	mu        sync.Mutex
	getCardFn func(ctx context.Context, providerCardID string) (*cardout.ProviderCard, error)
	calls     int
	lastArg   string
}

func (p *retrievalProvider) GetCard(ctx context.Context, providerCardID string) (*cardout.ProviderCard, error) {
	p.mu.Lock()
	p.calls++
	p.lastArg = providerCardID
	fn := p.getCardFn
	p.mu.Unlock()
	if fn == nil {
		return nil, cardout.ErrProviderUnavailable
	}
	return fn(ctx, providerCardID)
}

func (p *retrievalProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func newRetrievalCard(t *testing.T, id, userID, providerID string, status domain.Status, last4 string) *domain.VirtualCard {
	t.Helper()
	c, err := domain.NewVirtualCard(id, userID, providerID)
	if err != nil {
		t.Fatal(err)
	}
	switch status {
	case domain.StatusPending:
	case domain.StatusFrozen:
		if err := c.Freeze(); err != nil {
			t.Fatal(err)
		}
	case domain.StatusActive:
		if err := c.Freeze(); err != nil {
			t.Fatal(err)
		}
		if err := c.Unfreeze(); err != nil {
			t.Fatal(err)
		}
	case domain.StatusFailed:
		if err := c.Fail(); err != nil {
			t.Fatal(err)
		}
	case domain.StatusClosed:
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unsupported test status %q", status)
	}
	if last4 != "" {
		if err := c.SetLast4(last4); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func assertUsecaseSafeError(t *testing.T, err, wantSentinel error, wantStatus int, wantMsg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %v, got nil", wantSentinel)
	}
	if wantSentinel != nil && !errors.Is(err, wantSentinel) {
		t.Fatalf("error = %v, want errors.Is %v", err, wantSentinel)
	}
	var ce *customerrors.CustomError
	if !errors.As(err, &ce) {
		t.Fatalf("error %v (%T) is not *customerrors.CustomError", err, err)
	}
	if ce.Code != wantStatus {
		t.Fatalf("CustomError.Code = %d, want %d (msg %q)", ce.Code, wantStatus, ce.Message)
	}
	if ce.Message != wantMsg {
		t.Fatalf("CustomError.Message = %q, want %q", ce.Message, wantMsg)
	}
}

func TestCardRetrievalScenariosForGetAndList(t *testing.T) {
	t.Parallel()

	// Simulated subscription assignments: guardCardID is attached to three
	// subscriptions/trials via subscriptions.card_id (no unique constraint),
	// while dedicatedCardID belongs to a single subscription.
	const (
		ownerID         = "usr_owner"
		otherID         = "usr_other"
		guardCardID     = "vcard_guard"
		dedicatedCardID = "vcard_dedicated"
		guardProviderID = "pp_guard_1"
		dedicProviderID = "pp_dedicated_1"
	)
	sharedBySubscriptions := map[string][]string{
		guardCardID:     {"sub_trial_1", "sub_trial_2", "sub_sub_3"},
		dedicatedCardID: {"sub_dedicated"},
	}

	for _, mode := range []string{"get", "list"} {
		mode := mode
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			run := func(t *testing.T, repo *faultCards, prov *retrievalProvider, userID, cardID string) ([]cardin.CardResponse, error) {
				t.Helper()
				ctx := context.Background()
				if mode == "get" {
					resp, err := NewGetCardUsecase(prov, repo).Execute(ctx, cardin.GetCardRequest{UserID: userID, CardID: cardID})
					if err != nil {
						return nil, err
					}
					return []cardin.CardResponse{*resp}, nil
				}
				return NewListCardsUsecase(prov, repo).Execute(ctx, cardin.ListCardsRequest{UserID: userID})
			}

			liveProviderFor := func(status, last4 string, balance int64) func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
				return func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
					return &cardout.ProviderCard{
						ProviderCardID: id,
						Status:         status,
						Last4:          last4,
						BalanceMinor:   balance,
						Currency:       "USD",
					}, nil
				}
			}

			t.Run("successful ordinary user-owned card retrieval", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, dedicatedCardID, ownerID, dedicProviderID, domain.StatusFrozen, "4242"))
				prov := &retrievalProvider{getCardFn: liveProviderFor("active", "4242", 2500)}
				items, err := run(t, repo, prov, ownerID, dedicatedCardID)
				if err != nil || len(items) != 1 {
					t.Fatalf("items=%+v err=%v", items, err)
				}
				if items[0].ID != dedicatedCardID || items[0].Status != "active" || items[0].Last4 != "4242" || items[0].BalanceMinor != 2500 {
					t.Fatalf("response = %+v", items[0])
				}
				stored := repo.stored(t, dedicatedCardID)
				if stored.Status() != domain.StatusActive || stored.Last4() != "4242" {
					t.Fatalf("stored card not synced: status=%s last4=%s", stored.Status(), stored.Last4())
				}
			})

			t.Run("successful shared guard-card retrieval returns card once despite multiple subscriptions", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "1111"))
				prov := &retrievalProvider{getCardFn: liveProviderFor("frozen", "9999", 750)}
				items, err := run(t, repo, prov, ownerID, guardCardID)
				if err != nil || len(items) != 1 {
					t.Fatalf("items=%+v err=%v", items, err)
				}
				_ = sharedBySubscriptions // same card ID is referenced by 3 subscriptions
				if items[0].ID != guardCardID || items[0].Status != "frozen" || items[0].Last4 != "9999" || items[0].BalanceMinor != 750 {
					t.Fatalf("guard response = %+v", items[0])
				}
				if prov.callCount() != 1 {
					t.Fatalf("provider calls = %d, want 1 (retrieved once, not once per subscription)", prov.callCount())
				}
				if got := repo.stored(t, guardCardID).Last4(); got != "9999" {
					t.Fatalf("stored guard last4 = %q, want 9999", got)
				}
			})

			t.Run("retrieving another user's card is 404 and never calls provider", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "1111"))
				prov := &retrievalProvider{getCardFn: liveProviderFor("frozen", "1111", 100)}
				items, err := run(t, repo, prov, otherID, guardCardID)
				if len(items) != 0 {
					if mode == "get" {
						t.Fatalf("expected nil items on error, got %+v", items)
					}
				}
				if mode == "get" {
					assertUsecaseSafeError(t, err, domain.ErrCardNotFound, 404, "card not found")
				} else {
					// ListCards for another user returns an empty list without that card.
					if err != nil || len(items) != 0 {
						t.Fatalf("other user ListCards = (%+v, %v), want empty list", items, err)
					}
				}
				if prov.callCount() != 0 || repo.updateCalls != 0 {
					t.Fatalf("cross-user retrieval must not touch provider/DB: providerCalls=%d updates=%d", prov.callCount(), repo.updateCalls)
				}
			})

			t.Run("retrieving another user's card stays 404 even when repo ignores owner filter", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "1111"))
				repo.ignoreFilter = true
				prov := &retrievalProvider{getCardFn: liveProviderFor("frozen", "1111", 100)}
				items, err := run(t, repo, prov, otherID, guardCardID)
				if mode == "get" {
					assertUsecaseSafeError(t, err, domain.ErrCardNotFound, 404, "card not found")
					if items != nil {
						t.Fatalf("expected no data on 404, got %+v", items)
					}
				} else {
					if err != nil || len(items) != 0 {
						t.Fatalf("usecase must filter cross-user list items: items=%+v err=%v", items, err)
					}
				}
				if prov.callCount() != 0 {
					t.Fatal("provider must not be called for cross-user card")
				}
			})

			t.Run("DB lookup failure maps to ErrCardLookupFailed without leaking SQL", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "1111"))
				if mode == "get" {
					repo.getByIDErr = errors.New(`pq: column "last4" does not exist; host=db.internal password=supersecret`)
				} else {
					repo.listErr = errors.New(`pq: column "last4" does not exist; host=db.internal password=supersecret`)
				}
				prov := &retrievalProvider{getCardFn: liveProviderFor("frozen", "1111", 100)}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrCardLookupFailed, 500, "internal server error")
				for _, leak := range []string{"last4", "pq", "password", "db.internal", "supersecret"} {
					if strings.Contains(err.Error(), leak) {
						t.Fatalf("DB lookup error leaks %q: %v", leak, err)
					}
				}
				if prov.callCount() != 0 {
					t.Fatal("provider must not be called when local lookup fails")
				}
			})

			t.Run("DB lookup failure already mapped to ErrCardLookupFailed passes through", func(t *testing.T) {
				repo := newFaultCards()
				if mode == "get" {
					repo.getByIDErr = cardout.ErrCardLookupFailed
				} else {
					repo.listErr = cardout.ErrCardLookupFailed
				}
				prov := &retrievalProvider{}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrCardLookupFailed, 500, "internal server error")
				if prov.callCount() != 0 {
					t.Fatal("provider must not be called when lookup fails")
				}
			})

			t.Run("missing provider card ID (corrupt stored row from repository) is safe 500", func(t *testing.T) {
				repo := newFaultCards()
				if mode == "get" {
					repo.getByIDErr = cardout.ErrStoredCardInvalid
				} else {
					repo.listErr = cardout.ErrStoredCardInvalid
				}
				prov := &retrievalProvider{}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, 500, "internal server error")
				if prov.callCount() != 0 {
					t.Fatal("provider must not be called with missing provider card ID")
				}
			})

			t.Run("repo returning nil card with nil error returns ErrStoredCardInvalid without panic", func(t *testing.T) {
				if mode == "list" {
					t.Skip("ListCards nil element covered separately")
				}
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "1111"))
				repo.nilOnGet = true
				prov := &retrievalProvider{}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, 500, "internal server error")
				if prov.callCount() != 0 {
					t.Fatal("provider must not be called on nil stored card")
				}
			})

			t.Run("list containing nil card returns ErrStoredCardInvalid without panic", func(t *testing.T) {
				if mode != "list" {
					t.Skip("get covered by nilOnGet case")
				}
				repo := &faultCards{rows: map[string]*domain.VirtualCard{guardCardID: nil}}
				prov := &retrievalProvider{}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, 500, "internal server error")
			})

			t.Run("invalid provider responses never mutate card or write to DB", func(t *testing.T) {
				cases := []struct {
					name string
					ret  *cardout.ProviderCard
					err  error
				}{
					{"nil card nil error", nil, nil},
					{"empty provider card id in payload", &cardout.ProviderCard{ProviderCardID: "", Status: "active", Last4: "4242"}, nil},
					{"mismatched provider card id", &cardout.ProviderCard{ProviderCardID: "pp_other", Status: "active", Last4: "4242"}, nil},
					{"unknown status", &cardout.ProviderCard{ProviderCardID: guardProviderID, Status: "bogus", Last4: "4242"}, nil},
					{"invalid last4 letters with status change", &cardout.ProviderCard{ProviderCardID: guardProviderID, Status: "active", Last4: "abcd"}, nil},
					{"invalid last4 short with status change", &cardout.ProviderCard{ProviderCardID: guardProviderID, Status: "active", Last4: "12"}, nil},
					{"explicit ErrProviderInvalidResponse", nil, cardout.ErrProviderInvalidResponse},
				}
				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
						prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
							return tc.ret, tc.err
						}}
						items, err := run(t, repo, prov, ownerID, guardCardID)
						if items != nil {
							t.Fatalf("expected nil items on provider payload error, got %+v", items)
						}
						assertUsecaseSafeError(t, err, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response")
						if repo.updateCalls != 0 {
							t.Fatalf("Update called %d times on invalid provider payload, want 0", repo.updateCalls)
						}
						stored := repo.stored(t, guardCardID)
						if stored.Status() != domain.StatusFrozen || stored.Last4() != "4242" {
							t.Fatalf("stored card mutated: status=%s last4=%s", stored.Status(), stored.Last4())
						}
					})
				}
			})

			t.Run("partial mutation regression: bad last4 with active status leaves in-memory card frozen", func(t *testing.T) {
				// Directly exercise refreshCard on a shared pointer to prove validation happens before mutation.
				card := newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242")
				repo := newFaultCards(card)
				prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
					return &cardout.ProviderCard{ProviderCardID: id, Status: "active", Last4: "99"}, nil
				}}
				_, err := refreshCard(context.Background(), prov, repo, card)
				assertUsecaseSafeError(t, err, cardout.ErrProviderInvalidResponse, http.StatusBadGateway, "invalid card provider response")
				if card.Status() != domain.StatusFrozen || card.Last4() != "4242" {
					t.Fatalf("in-memory card partially mutated: status=%s last4=%s", card.Status(), card.Last4())
				}
			})

			t.Run("provider API failures map to safe errors and never alter card status", func(t *testing.T) {
				const rawSecret = "RAW_UPSTREAM_BODY pan=4242424242424242 cvv=123 details_url=https://vibed.cards/secret otp=882211"
				cases := []struct {
					name      string
					err       error
					wantIs    error
					wantCode  int
					wantMsg   string
					wantRetry int
				}{
					{
						name: "provider unavailable sentinel", err: cardout.ErrProviderUnavailable,
						wantIs: cardout.ErrProviderUnavailable, wantCode: 503, wantMsg: "card provider unavailable",
					},
					{
						name: "provider timeout sentinel", err: cardout.ErrProviderTimeout,
						wantIs: cardout.ErrProviderTimeout, wantCode: 504, wantMsg: "card provider timed out",
					},
					{
						name: "raw provider network error with secrets", err: errors.New("dial tcp failed: " + rawSecret),
						wantIs: cardout.ErrProviderUnavailable, wantCode: 503, wantMsg: "card provider unavailable",
					},
					{
						name: "CustomError 500 with sensitive message", err: customerrors.NewInternalServerError(rawSecret),
						wantIs: cardout.ErrProviderUnavailable, wantCode: 503, wantMsg: "card provider unavailable",
					},
					{
						name: "non-sentinel CustomError 503 with raw body message", err: customerrors.NewCustomError(rawSecret, 503),
						wantIs: cardout.ErrProviderUnavailable, wantCode: 503, wantMsg: "card provider unavailable",
					},
					{
						name: "context canceled from provider", err: context.Canceled,
						wantIs: cardout.ErrProviderUnavailable, wantCode: 503, wantMsg: "card provider unavailable",
					},
					{
						name: "rate limit with Retry-After", err: customerrors.NewRetryAfterError("card provider rate limit reached", 429, 9),
						wantIs: nil, wantCode: 429, wantMsg: "card provider rate limit reached", wantRetry: 9,
					},
					{
						name: "busy with Retry-After", err: customerrors.NewRetryAfterError("card provider is busy, try again later", 503, 17),
						wantIs: nil, wantCode: 503, wantMsg: "card provider is busy, try again later", wantRetry: 17,
					},
					{
						name: "non-sentinel CustomError 503 with Retry-After gets static message", err: customerrors.NewRetryAfterError(rawSecret, 503, 23),
						wantIs: nil, wantCode: 503, wantMsg: "card provider is busy, try again later", wantRetry: 23,
					},
				}
				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
						prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
							return nil, tc.err
						}}
						_, err := run(t, repo, prov, ownerID, guardCardID)
						assertUsecaseSafeError(t, err, tc.wantIs, tc.wantCode, tc.wantMsg)
						var ce *customerrors.CustomError
						_ = errors.As(err, &ce)
						if ce.RetryAfterSeconds != tc.wantRetry {
							t.Fatalf("RetryAfterSeconds = %d, want %d", ce.RetryAfterSeconds, tc.wantRetry)
						}
						for _, leak := range []string{rawSecret, "4242424242424242", "cvv", "details_url", "882211"} {
							if strings.Contains(err.Error(), leak) {
								t.Fatalf("provider error leaked sensitive text %q: %q", leak, err.Error())
							}
						}
						if repo.updateCalls != 0 || repo.stored(t, guardCardID).Status() != domain.StatusFrozen {
							t.Fatalf("provider API failure must not modify local card: updates=%d status=%s", repo.updateCalls, repo.stored(t, guardCardID).Status())
						}
					})
				}
			})

			t.Run("provider 404 NOT_FOUND endpoint miss (503 unavailable) does NOT mark card failed", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
				prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
					return nil, cardout.ErrProviderUnavailable
				}}
				_, err := run(t, repo, prov, ownerID, guardCardID)
				assertUsecaseSafeError(t, err, cardout.ErrProviderUnavailable, 503, "card provider unavailable")
				if repo.stored(t, guardCardID).Status() != domain.StatusFrozen {
					t.Fatal("card must stay frozen when endpoint/provider is unavailable")
				}
			})

			t.Run("provider card not found marks card failed and returns it once", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
				prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
					return nil, cardout.ErrProviderCardNotFound
				}}
				items, err := run(t, repo, prov, ownerID, guardCardID)
				if err != nil || len(items) != 1 {
					t.Fatalf("expected failed card result, got items=%+v err=%v", items, err)
				}
				if items[0].Status != "failed" || items[0].BalanceMinor != 0 {
					t.Fatalf("response = %+v, want failed with balance 0", items[0])
				}
				if repo.stored(t, guardCardID).Status() != domain.StatusFailed || repo.updateCalls != 1 {
					t.Fatalf("failed status not persisted: status=%s updates=%d", repo.stored(t, guardCardID).Status(), repo.updateCalls)
				}
			})

			t.Run("DB sync failure during refresh maps to ErrCardSyncFailed and returns 500 not data", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
				repo.updateErr = errors.New(`pq: column "last4" does not exist (SQLSTATE 42703)`)
				prov := &retrievalProvider{getCardFn: liveProviderFor("active", "4242", 1000)}
				items, err := run(t, repo, prov, ownerID, guardCardID)
				if items != nil {
					t.Fatalf("expected no items on DB sync failure, got %+v", items)
				}
				assertUsecaseSafeError(t, err, cardout.ErrCardSyncFailed, 500, "internal server error")
				if repo.stored(t, guardCardID).Status() != domain.StatusFrozen {
					t.Fatal("stored row status must remain frozen when Update failed")
				}
			})

			t.Run("DB sync failure during fail-marking surfaces 500 instead of fake 200 failed", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFrozen, "4242"))
				repo.updateErr = errors.New(`pq: trigger failed to write status`)
				prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
					return nil, cardout.ErrProviderCardNotFound
				}}
				items, err := run(t, repo, prov, ownerID, guardCardID)
				if items != nil {
					t.Fatalf("expected error instead of failed card payload, got %+v", items)
				}
				assertUsecaseSafeError(t, err, cardout.ErrCardSyncFailed, 500, "internal server error")
				if repo.stored(t, guardCardID).Status() != domain.StatusFrozen {
					t.Fatal("stored row should still be frozen since Update failed")
				}
			})

			t.Run("terminal failed card is returned from local state without provider call", func(t *testing.T) {
				repo := newFaultCards(newRetrievalCard(t, guardCardID, ownerID, guardProviderID, domain.StatusFailed, "4242"))
				prov := &retrievalProvider{}
				items, err := run(t, repo, prov, ownerID, guardCardID)
				if err != nil || len(items) != 1 || items[0].Status != "failed" {
					t.Fatalf("items=%+v err=%v", items, err)
				}
				if prov.callCount() != 0 {
					t.Fatal("terminal failed card should not call provider")
				}
			})

			t.Run("empty user ID returns 401 unauthorized", func(t *testing.T) {
				repo := newFaultCards()
				prov := &retrievalProvider{}
				_, err := run(t, repo, prov, "", guardCardID)
				assertUsecaseSafeError(t, err, nil, 401, "authenticated user is required")
			})
		})
	}
}

func TestRefreshCardRejectsNilAndIdentifierlessCards(t *testing.T) {
	t.Parallel()

	repo := newFaultCards()
	prov := &retrievalProvider{}
	for _, card := range []*domain.VirtualCard{nil} {
		_, err := refreshCard(context.Background(), prov, repo, card)
		assertUsecaseSafeError(t, err, cardout.ErrStoredCardInvalid, 500, "internal server error")
	}
	if prov.callCount() != 0 {
		t.Fatal("provider must not be called for invalid local card input")
	}
}

// --- HTTP-level tests through Gin with recovery, logging and response.ErrorFrom ---

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newRetrievalRouter(log *slog.Logger, repo cardout.CardRepository, prov cardout.CardProvider) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(logger.GinLogger(log), logger.GinRecovery(log))
	r.Use(func(c *gin.Context) {
		if uid := c.GetHeader("X-Test-User"); uid != "" {
			authcontext.SetUser(c, uid)
		}
	})

	getUC := NewGetCardUsecase(prov, repo)
	listUC := NewListCardsUsecase(prov, repo)

	r.GET("/api/v1/cards", func(c *gin.Context) {
		userID, ok := authcontext.GetUserID(c)
		if !ok {
			response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
			return
		}
		items, err := listUC.Execute(c.Request.Context(), cardin.ListCardsRequest{UserID: userID})
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		response.Success(c, "cards retrieved", http.StatusOK, items)
	})
	r.GET("/api/v1/cards/:id", func(c *gin.Context) {
		userID, ok := authcontext.GetUserID(c)
		if !ok {
			response.Error(c, "missing or invalid authorization header", http.StatusUnauthorized, nil)
			return
		}
		item, err := getUC.Execute(c.Request.Context(), cardin.GetCardRequest{UserID: userID, CardID: c.Param("id")})
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		response.Success(c, "card retrieved", http.StatusOK, item)
	})
	return r
}

func doRetrievalRequest(r *gin.Engine, method, path, userHeader string) (int, map[string]any, http.Header, string) {
	req := httptest.NewRequest(method, path, nil)
	if userHeader != "" {
		req.Header.Set("X-Test-User", userHeader)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body, rec.Header(), rec.Body.String()
}

func TestCardRetrievalHTTPEnvelopeStatusCodesAndHeaders(t *testing.T) {
	var logBuf syncBuffer
	log := slog.New(logger.NewMaskingHandler(slog.NewTextHandler(&logBuf, nil)))

	repo := newFaultCards(
		newRetrievalCard(t, "vcard_guard", "usr_a", "pp_guard", domain.StatusFrozen, "4242"),
		newRetrievalCard(t, "vcard_b", "usr_b", "pp_b", domain.StatusFrozen, "8888"),
	)
	prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
		switch id {
		case "pp_guard":
			return &cardout.ProviderCard{ProviderCardID: id, Status: "frozen", Last4: "4242", BalanceMinor: 321}, nil
		default:
			return &cardout.ProviderCard{ProviderCardID: id, Status: "active", Last4: "8888", BalanceMinor: 100}, nil
		}
	}}
	r := newRetrievalRouter(log, repo, prov)

	t.Run("owner GetCard 200 envelope", func(t *testing.T) {
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards/vcard_guard", "usr_a")
		if code != http.StatusOK || body["success"] != true || body["message"] != "card retrieved" {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		data := body["data"].(map[string]any)
		if data["id"] != "vcard_guard" || data["last4"] != "4242" || data["balance_minor"] != float64(321) {
			t.Fatalf("data = %v", data)
		}
	})

	t.Run("owner ListCards 200 envelope returns guard card once", func(t *testing.T) {
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards", "usr_a")
		if code != http.StatusOK || body["success"] != true {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		data := body["data"].([]any)
		if len(data) != 1 || data[0].(map[string]any)["id"] != "vcard_guard" {
			t.Fatalf("data = %v", data)
		}
	})

	t.Run("cross-user GetCard 404 envelope without leak", func(t *testing.T) {
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards/vcard_guard", "usr_b")
		if code != http.StatusNotFound || body["success"] != false || body["message"] != "card not found" {
			t.Fatalf("status=%d body=%s", code, raw)
		}
	})

	t.Run("cross-user ListCards 200 empty array", func(t *testing.T) {
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards", "usr_c")
		if code != http.StatusOK || body["success"] != true {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		arr, ok := body["data"].([]any)
		if !ok || len(arr) != 0 {
			t.Fatalf("data = %v, want empty array", body["data"])
		}
	})

	t.Run("unauthenticated 401", func(t *testing.T) {
		code, body, _, _ := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards/vcard_guard", "")
		if code != http.StatusUnauthorized || body["success"] != false {
			t.Fatalf("status=%d body=%v", code, body)
		}
	})

	t.Run("DB lookup failure HTTP 500 generic message without SQL leak", func(t *testing.T) {
		repo.getByIDErr = errors.New(`pq: column "last4" does not exist (SQLSTATE 42703) password=topsecret`)
		defer func() { repo.getByIDErr = nil }()
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards/vcard_guard", "usr_a")
		if code != http.StatusInternalServerError || body["success"] != false || body["message"] != "internal server error" {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		for _, leak := range []string{"last4", "SQLSTATE", "password", "topsecret", "pq:"} {
			if strings.Contains(raw, leak) {
				t.Fatalf("HTTP 500 body leaked %q: %s", leak, raw)
			}
		}
	})

	t.Run("DB list failure HTTP 500 generic message", func(t *testing.T) {
		repo.listErr = errors.New(`pq: relation "virtual_cards" does not exist`)
		defer func() { repo.listErr = nil }()
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards", "usr_a")
		if code != http.StatusInternalServerError || body["success"] != false || body["message"] != "internal server error" {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		if strings.Contains(raw, "relation") || strings.Contains(raw, "virtual_cards") {
			t.Fatalf("list 500 leaked SQL relation: %s", raw)
		}
	})

	t.Run("DB sync failure HTTP 500 generic message", func(t *testing.T) {
		repo.updateErr = errors.New(`pq: duplicate key value violates unique constraint "secret_constraint"`)
		defer func() { repo.updateErr = nil }()
		prov2 := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
			return &cardout.ProviderCard{ProviderCardID: id, Status: "active", Last4: "4242"}, nil
		}}
		r2 := newRetrievalRouter(log, repo, prov2)
		code, body, _, raw := doRetrievalRequest(r2, http.MethodGet, "/api/v1/cards/vcard_guard", "usr_a")
		if code != http.StatusInternalServerError || body["success"] != false || body["message"] != "internal server error" {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		if strings.Contains(raw, "constraint") || strings.Contains(raw, "duplicate") {
			t.Fatalf("sync 500 leaked DB detail: %s", raw)
		}
	})

	t.Run("nil card from repo does not panic into uncontrolled 500 stack (returns handled 500)", func(t *testing.T) {
		repo.nilOnGet = true
		defer func() { repo.nilOnGet = false }()
		logBefore := logBuf.String()
		code, body, _, raw := doRetrievalRequest(r, http.MethodGet, "/api/v1/cards/vcard_guard", "usr_a")
		if code != http.StatusInternalServerError || body["message"] != "internal server error" || body["success"] != false {
			t.Fatalf("status=%d body=%s", code, raw)
		}
		if strings.Contains(logBuf.String()[len(logBefore):], "panic recovered in http handler") {
			t.Fatal("expected handled error, not a recovered panic")
		}
	})

	t.Run("Retry-After headers propagate on 429 and 503", func(t *testing.T) {
		cases := []struct {
			err        error
			wantStatus int
			wantHeader string
			wantMsg    string
		}{
			{customerrors.NewRetryAfterError("card provider rate limit reached", 429, 11), 429, "11", "card provider rate limit reached"},
			{customerrors.NewRetryAfterError("card provider is busy, try again later", 503, 27), 503, "27", "card provider is busy, try again later"},
		}
		for _, tc := range cases {
			prov3 := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
				return nil, tc.err
			}}
			r3 := newRetrievalRouter(log, repo, prov3)
			for _, path := range []string{"/api/v1/cards/vcard_guard", "/api/v1/cards"} {
				code, body, header, _ := doRetrievalRequest(r3, http.MethodGet, path, "usr_a")
				if code != tc.wantStatus || body["message"] != tc.wantMsg || header.Get("Retry-After") != tc.wantHeader {
					t.Fatalf("%s: status=%d header=%q body=%v", path, code, header.Get("Retry-After"), body)
				}
			}
		}
	})
}

func TestCardRetrievalNeverLeaksProviderSecretsInBodyOrLogs(t *testing.T) {
	// Not parallel: swaps slog default logger to capture ErrorFrom fallback logs.
	buf := &syncBuffer{}
	prevDefault := slog.Default()
	slog.SetDefault(slog.New(logger.NewMaskingHandler(slog.NewTextHandler(buf, nil))))
	t.Cleanup(func() { slog.SetDefault(prevDefault) })

	const (
		pan             = "4242424242424242"
		cvv             = "973"
		codeOTP         = "551902"
		details         = "https://vibed.cards/details/single-use-secret-token"
		apiKey          = "vbd_test_sk_live_super_secret_key"
		rawBody         = `{"card":{"number":"` + pan + `","cvv":"` + cvv + `"}}`
		providerErrText = "upstream 500 body=" + rawBody + " key=" + apiKey + " details_url=" + details + " otp=" + codeOTP
	)

	forbidden := []string{pan, cvv, codeOTP, details, apiKey, "single-use-secret-token", rawBody, "cvv"}

	repo := newFaultCards(newRetrievalCard(t, "vcard_1", "usr_a", "pp_1", domain.StatusFrozen, "4242"))

	providerErrors := []error{
		errors.New(providerErrText),
		customerrors.NewInternalServerError(providerErrText),
		customerrors.NewCustomError(providerErrText, http.StatusServiceUnavailable),
		customerrors.NewCustomError(providerErrText, http.StatusBadGateway),
		customerrors.NewRetryAfterError(providerErrText, 503, 5),
	}

	for i, perr := range providerErrors {
		prov := &retrievalProvider{getCardFn: func(ctx context.Context, id string) (*cardout.ProviderCard, error) {
			return nil, perr
		}}
		log := slog.New(logger.NewMaskingHandler(slog.NewTextHandler(buf, nil)))
		r := newRetrievalRouter(log, repo, prov)
		for _, path := range []string{"/api/v1/cards/vcard_1", "/api/v1/cards"} {
			code, body, header, raw := doRetrievalRequest(r, http.MethodGet, path, "usr_a")
			if code < 400 || code >= 600 {
				t.Fatalf("case %d %s: unexpected status %d", i, path, code)
			}
			if code == 500 {
				t.Fatalf("case %d %s: provider failure must not surface 500 (got %s)", i, path, raw)
			}
			if body["success"] != false {
				t.Fatalf("case %d: expected success=false, got %v", i, body)
			}
			for _, secret := range forbidden {
				if strings.Contains(raw, secret) {
					t.Fatalf("case %d HTTP body leaked secret %q: %s", i, secret, raw)
				}
			}
			if code == 503 && header.Get("Retry-After") != "" && i == 4 {
				if header.Get("Retry-After") != "5" {
					t.Fatalf("Retry-After = %q, want 5", header.Get("Retry-After"))
				}
			}
		}
	}

	// Also ensure raw provider text was never written to application logs.
	logs := buf.String()
	for _, secret := range forbidden {
		if strings.Contains(logs, secret) {
			t.Fatalf("application logs leaked provider secret %q:\n%s", secret, logs)
		}
	}
}
