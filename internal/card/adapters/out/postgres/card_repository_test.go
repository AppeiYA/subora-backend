package cardpostgres_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/postgres"
	"github.com/AppeiYA/subora-backend/internal/card/adapters/out/postgres/models"
	"github.com/AppeiYA/subora-backend/internal/card/domain"
	cardout "github.com/AppeiYA/subora-backend/internal/card/ports/out"
	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/db"
	customerrors "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/errors"
)

type stubResult struct {
	affected int64
	err      error
}

func (r stubResult) LastInsertId() (int64, error) { return 0, nil }
func (r stubResult) RowsAffected() (int64, error) { return r.affected, r.err }

type stubExecutor struct {
	db.Executor

	getErr    error
	selectErr error
	execErr   error
	result    sql.Result

	rows []models.CardModel

	getDest          any
	getQuery         string
	getArgs          []any
	selectQuery      string
	selectArgs       []any
	namedExecQuery   string
	namedExecArg     any
	namedExecInvoked int
}

func (s *stubExecutor) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	s.getDest = dest
	s.getQuery = query
	s.getArgs = args
	if s.getErr != nil {
		return s.getErr
	}
	if row, ok := dest.(*models.CardModel); ok && len(s.rows) > 0 {
		*row = s.rows[0]
	}
	return nil
}

func (s *stubExecutor) SelectContext(ctx context.Context, dest any, query string, args ...any) error {
	s.selectQuery = query
	s.selectArgs = args
	if s.selectErr != nil {
		return s.selectErr
	}
	if rows, ok := dest.(*[]models.CardModel); ok {
		*rows = append((*rows)[:0], s.rows...)
	}
	return nil
}

func (s *stubExecutor) NamedExecContext(ctx context.Context, query string, arg any) (sql.Result, error) {
	s.namedExecInvoked++
	s.namedExecQuery = query
	s.namedExecArg = arg
	if s.execErr != nil {
		return nil, s.execErr
	}
	if s.result != nil {
		return s.result, nil
	}
	return stubResult{affected: 1}, nil
}

func newRepoWithExec(exec db.Executor) (*cardpostgres.CardRepository, context.Context) {
	repo := cardpostgres.NewCardRepository(db.NewRepository(db.New(nil)))
	return repo, db.WithExecutor(context.Background(), exec)
}

func validCardModel() models.CardModel {
	last4 := "4242"
	return models.CardModel{
		ID:             "vcard_1",
		UserID:         "usr_1",
		ProviderCardID: "pp_card_1",
		Status:         "frozen",
		Last4:          &last4,
		CreatedAt:      time.Now().UTC(),
	}
}

func domainCard(t *testing.T) *domain.VirtualCard {
	t.Helper()
	c, err := domain.NewVirtualCard("vcard_1", "usr_1", "pp_card_1")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Freeze(); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLast4("4242"); err != nil {
		t.Fatal(err)
	}
	return c
}

func assertSentinel(t *testing.T, err, wantSentinel error, wantStatus int, wantMsg string) {
	t.Helper()
	if !errors.Is(err, wantSentinel) {
		t.Fatalf("error = %v, want errors.Is %v", err, wantSentinel)
	}
	var ce *customerrors.CustomError
	if !errors.As(err, &ce) {
		t.Fatalf("error %v (%T) is not a *customerrors.CustomError", err, err)
	}
	if ce.Code != wantStatus || ce.Message != wantMsg {
		t.Fatalf("CustomError = {Code:%d, Message:%q}, want {%d, %q}", ce.Code, ce.Message, wantStatus, wantMsg)
	}
}

func TestCardRepositoryGetByIDOwnershipAndNotFound(t *testing.T) {
	t.Parallel()

	exec := &stubExecutor{rows: []models.CardModel{validCardModel()}}
	repo, ctx := newRepoWithExec(exec)

	card, err := repo.GetByID(ctx, "usr_1", "vcard_1")
	if err != nil || card.ID() != "vcard_1" || card.UserID() != "usr_1" || card.Last4() != "4242" {
		t.Fatalf("GetByID = %+v, err = %v", card, err)
	}
	if !strings.Contains(exec.getQuery, "WHERE id = $1 AND user_id = $2") {
		t.Fatalf("GetByID query is not user-scoped: %s", exec.getQuery)
	}
	if len(exec.getArgs) != 2 || exec.getArgs[0] != "vcard_1" || exec.getArgs[1] != "usr_1" {
		t.Fatalf("GetByID args = %v, want [vcard_1 usr_1] (id first, user_id second)", exec.getArgs)
	}

	// Missing row stays domain.ErrCardNotFound (404), not ErrCardLookupFailed.
	exec.getErr = sql.ErrNoRows
	if _, err := repo.GetByID(ctx, "usr_1", "missing"); !errors.Is(err, domain.ErrCardNotFound) {
		t.Fatalf("sql.ErrNoRows error = %v, want domain.ErrCardNotFound", err)
	}
	var ce *customerrors.CustomError
	if errors.Is(err, cardout.ErrCardLookupFailed) {
		t.Fatal("not-found must not be classified as lookup failure")
	}
	if !errors.As(domain.ErrCardNotFound, &ce) || ce.Code != 404 || ce.Message != "card not found" {
		t.Fatalf("ErrCardNotFound = %+v, want 404 card not found", ce)
	}
}

func TestCardRepositoryLookupFailuresNeverLeakSQLOrSchemaDetails(t *testing.T) {
	t.Parallel()

	const rawSQLDetail = `column "last4" does not exist`
	pqErr := &pq.Error{Code: "42703", Message: rawSQLDetail}

	exec := &stubExecutor{getErr: pqErr, selectErr: pqErr}
	repo, ctx := newRepoWithExec(exec)

	_, errGet := repo.GetByID(ctx, "usr_1", "vcard_1")
	assertSentinel(t, errGet, cardout.ErrCardLookupFailed, 500, "internal server error")

	_, errList := repo.ListByUserID(ctx, "usr_1")
	assertSentinel(t, errList, cardout.ErrCardLookupFailed, 500, "internal server error")

	_, errByProvider := repo.GetByProviderCardID(ctx, "pp_card_1")
	assertSentinel(t, errByProvider, cardout.ErrCardLookupFailed, 500, "internal server error")

	// Distinct sentinel values allow programmatic distinction despite identical safe text.
	if cardout.ErrCardLookupFailed == cardout.ErrCardSyncFailed ||
		cardout.ErrCardSyncFailed == cardout.ErrStoredCardInvalid ||
		cardout.ErrCardLookupFailed == cardout.ErrStoredCardInvalid {
		t.Fatal("storage sentinels must be distinct values")
	}
	for _, sentinel := range []*customerrors.CustomError{cardout.ErrCardLookupFailed, cardout.ErrCardSyncFailed, cardout.ErrStoredCardInvalid} {
		if sentinel.Message == rawSQLDetail || strings.Contains(sentinel.Message, "last4") || strings.Contains(sentinel.Message, "pq") {
			t.Fatalf("sentinel leaks SQL detail: %q", sentinel.Message)
		}
	}
}

func TestCardRepositoryCorruptRowsReturnStoredCardInvalidNot400(t *testing.T) {
	t.Parallel()

	badLast4 := "ab"
	cases := []struct {
		name string
		row  models.CardModel
	}{
		{"empty provider_card_id", func() models.CardModel { m := validCardModel(); m.ProviderCardID = ""; return m }()},
		{"empty user_id", func() models.CardModel { m := validCardModel(); m.UserID = ""; return m }()},
		{"empty id", func() models.CardModel { m := validCardModel(); m.ID = ""; return m }()},
		{"invalid stored status", func() models.CardModel { m := validCardModel(); m.Status = "broken"; return m }()},
		{"invalid stored last4", func() models.CardModel { m := validCardModel(); m.Last4 = &badLast4; return m }()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			exec := &stubExecutor{rows: []models.CardModel{tc.row}}
			repo, ctx := newRepoWithExec(exec)

			_, errGet := repo.GetByID(ctx, "usr_1", tc.row.ID)
			assertSentinel(t, errGet, cardout.ErrStoredCardInvalid, 500, "internal server error")

			_, errList := repo.ListByUserID(ctx, "usr_1")
			assertSentinel(t, errList, cardout.ErrStoredCardInvalid, 500, "internal server error")

			_, errByProvider := repo.GetByProviderCardID(ctx, "pp_card_1")
			assertSentinel(t, errByProvider, cardout.ErrStoredCardInvalid, 500, "internal server error")
		})
	}
}

func TestCardRepositoryListByUserIDFiltersAndScopes(t *testing.T) {
	t.Parallel()

	other := validCardModel()
	other.ID = "vcard_other"
	other.UserID = "usr_other"
	exec := &stubExecutor{rows: []models.CardModel{validCardModel(), other}}
	repo, ctx := newRepoWithExec(exec)

	cards, err := repo.ListByUserID(ctx, "usr_1")
	if err != nil {
		t.Fatalf("ListByUserID: %v", err)
	}
	if len(cards) != 1 || cards[0].UserID() != "usr_1" {
		t.Fatalf("ListByUserID leaked another user's row: %+v", cards)
	}
	if !strings.Contains(exec.selectQuery, "WHERE user_id = $1") {
		t.Fatalf("ListByUserID query not user-scoped: %s", exec.selectQuery)
	}
	if len(exec.selectArgs) != 1 || exec.selectArgs[0] != "usr_1" {
		t.Fatalf("ListByUserID args = %v", exec.selectArgs)
	}
}

func TestCardRepositoryUpdateAndSaveFailures(t *testing.T) {
	t.Parallel()

	card := domainCard(t)

	// Update write failure -> ErrCardSyncFailed (not raw pq error, not ErrCardNotFound).
	exec := &stubExecutor{execErr: errors.New(`pq: deadlock detected; password=do-not-leak`)}
	repo, ctx := newRepoWithExec(exec)
	err := repo.Update(ctx, card)
	assertSentinel(t, err, cardout.ErrCardSyncFailed, 500, "internal server error")
	if strings.Contains(err.Error(), "password") || strings.Contains(err.Error(), "deadlock") {
		t.Fatalf("update error leaks driver text: %q", err.Error())
	}
	if !strings.Contains(exec.namedExecQuery, "WHERE id = :id AND user_id = :user_id") {
		t.Fatalf("Update query missing user_id scope: %s", exec.namedExecQuery)
	}
	if m, ok := exec.namedExecArg.(*models.CardModel); !ok || m.UserID != "usr_1" || m.ID != "vcard_1" {
		t.Fatalf("Update named args = %+v, want CardModel with owner user id", exec.namedExecArg)
	}

	// RowsAffected failure -> ErrCardSyncFailed.
	exec.execErr = nil
	exec.result = stubResult{err: errors.New("driver rows affected failure")}
	assertSentinel(t, repo.Update(ctx, card), cardout.ErrCardSyncFailed, 500, "internal server error")

	// Zero rows affected (concurrent delete or non-owner) -> domain.ErrCardNotFound.
	exec.result = stubResult{affected: 0}
	if err := repo.Update(ctx, card); !errors.Is(err, domain.ErrCardNotFound) {
		t.Fatalf("affected=0 error = %v, want domain.ErrCardNotFound", err)
	}

	// Success -> nil.
	exec.result = stubResult{affected: 1}
	if err := repo.Update(ctx, card); err != nil {
		t.Fatalf("successful Update = %v", err)
	}

	// Save failure -> ErrCardSyncFailed.
	exec.execErr = errors.New(`pq: column "last4" of relation "virtual_cards" does not exist`)
	assertSentinel(t, repo.Save(ctx, card), cardout.ErrCardSyncFailed, 500, "internal server error")

	// Nil cards never panic.
	if err := repo.Update(ctx, nil); !errors.Is(err, cardout.ErrStoredCardInvalid) {
		t.Fatalf("Update(nil) = %v, want ErrStoredCardInvalid", err)
	}
	if err := repo.Save(ctx, nil); !errors.Is(err, cardout.ErrStoredCardInvalid) {
		t.Fatalf("Save(nil) = %v, want ErrStoredCardInvalid", err)
	}
}
