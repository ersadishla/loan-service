package inmemory

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"amartha/loan-service/internal/entity"
)

func newLoan(id entity.LoanID) *entity.Loan {
	l, err := entity.NewLoan(id, "B-1", entity.Rupiah(5_000_000), decimal.RequireFromString("0.10"), decimal.RequireFromString("0.05"))
	if err != nil {
		panic(err)
	}
	return l
}

func TestCreateThenFindByID(t *testing.T) {
	ctx := context.Background()
	repo := New()
	if err := repo.Create(ctx, newLoan("L-100")); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.FindByID(ctx, "L-100")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if got.ID() != "L-100" {
		t.Fatalf("id = %q, want L-100", got.ID())
	}
}

func TestCreateDuplicateReturnsExists(t *testing.T) {
	ctx := context.Background()
	repo := New()
	if err := repo.Create(ctx, newLoan("L-100")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.Create(ctx, newLoan("L-100")); !errors.Is(err, entity.ErrLoanExists) {
		t.Fatalf("err = %v, want ErrLoanExists", err)
	}
}

func TestFindByIDNotFound(t *testing.T) {
	if _, err := New().FindByID(context.Background(), "missing"); !errors.Is(err, entity.ErrLoanNotFound) {
		t.Fatalf("err = %v, want ErrLoanNotFound", err)
	}
}
