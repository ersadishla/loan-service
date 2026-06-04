package usecase

import (
	"context"

	"amartha/loan-service/internal/entity"
)

// LoanRepository is the persistence port. Declared here (the consumer) so the
// adapter satisfies it structurally without importing this package.
type LoanRepository interface {
	// Create inserts a new loan, or returns entity.ErrLoanExists.
	Create(ctx context.Context, loan *entity.Loan) error
	// FindByID returns a loan, or entity.ErrLoanNotFound.
	FindByID(ctx context.Context, id entity.LoanID) (*entity.Loan, error)
	// Update runs mutate against the loan atomically (load-modify-save).
	Update(ctx context.Context, id entity.LoanID, mutate func(*entity.Loan) error) (*entity.Loan, error)
}

// AgreementService generates the agreement-letter link for a fully-funded loan.
type AgreementService interface {
	Generate(ctx context.Context, loan *entity.Loan) (link string, err error)
}

// NotificationSender notifies a loan's investors, passing the agreement link.
type NotificationSender interface {
	NotifyInvestors(ctx context.Context, loan *entity.Loan, agreementLink string) error
}
