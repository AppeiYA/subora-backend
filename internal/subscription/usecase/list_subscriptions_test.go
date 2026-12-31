package usecase

import (
	"context"
	"errors"
	"testing"

	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
	"github.com/AppeiYA/subora-backend/internal/subscription/domain"
	subscriptionmocks "github.com/AppeiYA/subora-backend/internal/subscription/mocks"
	subscriptionin "github.com/AppeiYA/subora-backend/internal/subscription/ports/in"
)

func TestListSubscriptionsUsecase_Success(t *testing.T) {
	t.Parallel()

	var queriedUserID string
	repo := subscriptionmocks.NewMockSubscriptionRepository()
	repo.ListByUserIDFunc = func(ctx context.Context, userID string) ([]*domain.Subscription, error) {
		queriedUserID = userID
		return []*domain.Subscription{subscriptionmocks.ValidSubscription()}, nil
	}

	uc := NewListSubscriptionsUsecase(repo)

	resp, err := uc.Execute(context.Background(), subscriptionin.ListSubscriptionsRequest{
		UserID: subscriptionmocks.DefaultUserID,
	})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if queriedUserID != subscriptionmocks.DefaultUserID {
		t.Errorf("queried user = %q, want %q", queriedUserID, subscriptionmocks.DefaultUserID)
	}
	if len(resp) != 1 {
		t.Fatalf("len(resp) = %d, want 1", len(resp))
	}
	got := resp[0]
	if got.ID != subscriptionmocks.DefaultSubID {
		t.Errorf("ID = %q, want %q", got.ID, subscriptionmocks.DefaultSubID)
	}
	if got.Name != subscriptionmocks.DefaultName {
		t.Errorf("Name = %q, want %q", got.Name, subscriptionmocks.DefaultName)
	}
	if got.AmountMinor != 1999 || got.Currency != "USD" {
		t.Errorf("amount = %d %s, want 1999 USD", got.AmountMinor, got.Currency)
	}
	if got.BillingCycle != "monthly" || got.Status != "active" {
		t.Errorf("cycle/status = %s/%s, want monthly/active", got.BillingCycle, got.Status)
	}
	if got.NextBillingDate != "2027-01-15" {
		t.Errorf("NextBillingDate = %q, want 2027-01-15", got.NextBillingDate)
	}
	if got.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
}

func TestListSubscriptionsUsecase_Empty(t *testing.T) {
	t.Parallel()

	repo := subscriptionmocks.NewMockSubscriptionRepository()
	repo.ListByUserIDFunc = func(ctx context.Context, userID string) ([]*domain.Subscription, error) {
		return nil, nil
	}

	uc := NewListSubscriptionsUsecase(repo)
	resp, err := uc.Execute(context.Background(), subscriptionin.ListSubscriptionsRequest{UserID: subscriptionmocks.DefaultUserID})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if resp == nil {
		t.Fatal("expected empty slice, got nil")
	}
	if len(resp) != 0 {
		t.Fatalf("len(resp) = %d, want 0", len(resp))
	}
}

func TestListSubscriptionsUsecase_MissingUserID(t *testing.T) {
	t.Parallel()

	uc := NewListSubscriptionsUsecase(subscriptionmocks.NewMockSubscriptionRepository())
	_, err := uc.Execute(context.Background(), subscriptionin.ListSubscriptionsRequest{})
	expected := customerrors.NewUnauthorizedError("authenticated user is required")
	if err == nil || err.Error() != expected.Error() {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestListSubscriptionsUsecase_RepoError(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("query failed")
	repo := subscriptionmocks.NewMockSubscriptionRepository()
	repo.ListByUserIDFunc = func(ctx context.Context, userID string) ([]*domain.Subscription, error) {
		return nil, dbErr
	}

	uc := NewListSubscriptionsUsecase(repo)
	if _, err := uc.Execute(context.Background(), subscriptionin.ListSubscriptionsRequest{UserID: subscriptionmocks.DefaultUserID}); !errors.Is(err, dbErr) {
		t.Fatalf("expected dbErr, got %v", err)
	}
}
