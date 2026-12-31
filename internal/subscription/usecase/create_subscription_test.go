package usecase

import (
	"context"
	"errors"
	"testing"

	shareddomain "github.com/AppeiYA/subora-backend/internal/shared/domain"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionmocks "github.com/AppeiYA/subora-backend/internal/subscription/mocks"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func validCreateRequest() subscriptionin.CreateSubscriptionRequest {
	return subscriptionin.CreateSubscriptionRequest{
		UserID:          subscriptionmocks.DefaultUserID,
		Name:            subscriptionmocks.DefaultName,
		AmountMinor:     1999,
		Currency:        "USD",
		BillingCycle:    "monthly",
		NextBillingDate: "2027-01-15",
		IsTrial:         false,
	}
}

func TestCreateSubscriptionUsecase_Success(t *testing.T) {
	t.Parallel()

	var saved *domain.Subscription
	repo := subscriptionmocks.NewMockSubscriptionRepository()
	repo.SaveFunc = func(ctx context.Context, subscription *domain.Subscription) error {
		saved = subscription
		return nil
	}
	txCalled := false
	tx := subscriptionmocks.NewMockTransactionManager()
	tx.WithinTransactionFunc = func(ctx context.Context, fn func(context.Context) error) error {
		txCalled = true
		return fn(ctx)
	}

	uc := NewCreateSubscriptionUsecase(repo, subscriptionmocks.NewMockIDGenerator(), tx)

	resp, err := uc.Execute(context.Background(), validCreateRequest())
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !txCalled {
		t.Error("expected the write to run inside a transaction")
	}
	if saved == nil {
		t.Fatal("expected subscription to be saved, got nil")
	}
	if saved.ID() != "sub-generated" {
		t.Errorf("saved ID = %q, want sub-generated", saved.ID())
	}
	if saved.UserID() != subscriptionmocks.DefaultUserID {
		t.Errorf("saved UserID = %q, want %q", saved.UserID(), subscriptionmocks.DefaultUserID)
	}
	if resp.ID != "sub-generated" || resp.Status != "active" {
		t.Errorf("response = %+v, want active subscription sub-generated", resp)
	}
	if resp.AmountMinor != 1999 || resp.Currency != "USD" {
		t.Errorf("amount = %d %s, want 1999 USD", resp.AmountMinor, resp.Currency)
	}
	if resp.NextBillingDate != "2027-01-15" {
		t.Errorf("NextBillingDate = %q, want 2027-01-15", resp.NextBillingDate)
	}
	if resp.BillingCycle != "monthly" || resp.IsTrial {
		t.Errorf("unexpected cycle or trial flag: %+v", resp)
	}
}

func TestCreateSubscriptionUsecase_Trial(t *testing.T) {
	t.Parallel()

	repo := subscriptionmocks.NewMockSubscriptionRepository()
	uc := NewCreateSubscriptionUsecase(repo, subscriptionmocks.NewMockIDGenerator(), subscriptionmocks.NewMockTransactionManager())

	req := validCreateRequest()
	req.IsTrial = true
	req.BillingCycle = "yearly"

	resp, err := uc.Execute(context.Background(), req)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !resp.IsTrial {
		t.Error("expected IsTrial true")
	}
	if resp.BillingCycle != "yearly" {
		t.Errorf("BillingCycle = %q, want yearly", resp.BillingCycle)
	}
}

func TestCreateSubscriptionUsecase_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		mutate      func(*subscriptionin.CreateSubscriptionRequest)
		expectedErr error
	}{
		{"missing user id", func(r *subscriptionin.CreateSubscriptionRequest) { r.UserID = "" }, customerrors.NewUnauthorizedError("authenticated user is required")},
		{"empty name", func(r *subscriptionin.CreateSubscriptionRequest) { r.Name = "" }, domain.ErrNameRequired},
		{"zero amount", func(r *subscriptionin.CreateSubscriptionRequest) { r.AmountMinor = 0 }, shareddomain.ErrInvalidAmount},
		{"negative amount", func(r *subscriptionin.CreateSubscriptionRequest) { r.AmountMinor = -5 }, shareddomain.ErrInvalidAmount},
		{"non-USD currency", func(r *subscriptionin.CreateSubscriptionRequest) { r.Currency = "NGN" }, shareddomain.ErrUnsupportedCurrency},
		{"invalid cycle", func(r *subscriptionin.CreateSubscriptionRequest) { r.BillingCycle = "weekly" }, domain.ErrInvalidBillingCycle},
		{"invalid date", func(r *subscriptionin.CreateSubscriptionRequest) { r.NextBillingDate = "15-01-2027" }, domain.ErrInvalidBillingDate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			saved := false
			repo := subscriptionmocks.NewMockSubscriptionRepository()
			repo.SaveFunc = func(ctx context.Context, subscription *domain.Subscription) error {
				saved = true
				return nil
			}
			uc := NewCreateSubscriptionUsecase(repo, subscriptionmocks.NewMockIDGenerator(), subscriptionmocks.NewMockTransactionManager())

			req := validCreateRequest()
			tt.mutate(&req)

			_, err := uc.Execute(context.Background(), req)
			if err == nil {
				t.Fatalf("expected %v, got nil", tt.expectedErr)
			}
			if !errors.Is(err, tt.expectedErr) && err.Error() != tt.expectedErr.Error() {
				t.Fatalf("expected %v, got %v", tt.expectedErr, err)
			}
			if saved {
				t.Error("subscription must not be saved when validation fails")
			}
		})
	}
}

func TestCreateSubscriptionUsecase_SaveError(t *testing.T) {
	t.Parallel()

	saveErr := errors.New("insert failed")
	repo := subscriptionmocks.NewMockSubscriptionRepository()
	repo.SaveFunc = func(ctx context.Context, subscription *domain.Subscription) error {
		return saveErr
	}
	uc := NewCreateSubscriptionUsecase(repo, subscriptionmocks.NewMockIDGenerator(), subscriptionmocks.NewMockTransactionManager())

	if _, err := uc.Execute(context.Background(), validCreateRequest()); !errors.Is(err, saveErr) {
		t.Fatalf("expected saveErr, got %v", err)
	}
}

func TestCreateSubscriptionUsecase_IDGeneratorError(t *testing.T) {
	t.Parallel()

	genErr := errors.New("id generation failed")
	idGen := subscriptionmocks.NewMockIDGenerator()
	idGen.GenerateIDFunc = func(prefix string) (string, error) {
		return "", genErr
	}
	uc := NewCreateSubscriptionUsecase(subscriptionmocks.NewMockSubscriptionRepository(), idGen, subscriptionmocks.NewMockTransactionManager())

	if _, err := uc.Execute(context.Background(), validCreateRequest()); !errors.Is(err, genErr) {
		t.Fatalf("expected genErr, got %v", err)
	}
}

func TestCreateSubscriptionUsecase_ContextCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	uc := NewCreateSubscriptionUsecase(subscriptionmocks.NewMockSubscriptionRepository(), subscriptionmocks.NewMockIDGenerator(), subscriptionmocks.NewMockTransactionManager())

	if _, err := uc.Execute(ctx, validCreateRequest()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
