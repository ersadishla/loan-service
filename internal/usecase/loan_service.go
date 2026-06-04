// Package usecase holds the application services that orchestrate the Loan
// aggregate, its repository, and the side-effect ports.
package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/shopspring/decimal"

	"amartha/loan-service/internal/entity"
)

// loanIDPattern keeps loan IDs URL-path-safe so a created loan is addressable at
// GET /v1/loans/{id}. Addressability is an application concern, separate from the
// domain invariants in entity.NewLoan.
var loanIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type LoanService struct {
	loans      LoanRepository
	agreements AgreementService
	notifier   NotificationSender
}

func NewLoanService(loans LoanRepository, agreements AgreementService, notifier NotificationSender) *LoanService {
	return &LoanService{loans: loans, agreements: agreements, notifier: notifier}
}

// LoanView is a read-only snapshot so the aggregate doesn't leak past the
// application boundary.
type LoanView struct {
	ID            entity.LoanID
	BorrowerID    string
	Principal     entity.Money
	Rate          decimal.Decimal
	ROI           decimal.Decimal
	Status        entity.Status
	TotalInvested entity.Money
	Investments   []entity.Investment
	AgreementLink string
}

func (s *LoanService) CreateLoan(ctx context.Context, id entity.LoanID, borrowerID string, principal entity.Money, rate, roi decimal.Decimal) error {
	loan, err := entity.NewLoan(id, borrowerID, principal, rate, roi)
	if err != nil {
		return err
	}
	if !loanIDPattern.MatchString(string(id)) {
		return fmt.Errorf("%w: id may only contain letters, digits, '.', '_' and '-'", entity.ErrInvalidLoan)
	}
	return s.loans.Create(ctx, loan)
}

func (s *LoanService) Approve(ctx context.Context, id entity.LoanID, approval entity.Approval) error {
	_, err := s.loans.Update(ctx, id, func(l *entity.Loan) error { return l.Approve(approval) })
	return err
}

func (s *LoanService) Disburse(ctx context.Context, id entity.LoanID, d entity.Disbursement) error {
	_, err := s.loans.Update(ctx, id, func(l *entity.Loan) error { return l.Disburse(d) })
	return err
}

// AddInvestment records an investment. The investment and, if it completes the
// funding, the agreement generation run inside one atomic Update, so a failed
// generation rolls everything back (no "invested without agreement" state). Only
// the investment that completes funding leaves the loan invested, so the
// agreement is generated once; investors are then notified best-effort.
func (s *LoanService) AddInvestment(ctx context.Context, id entity.LoanID, inv entity.Investment) error {
	loan, err := s.loans.Update(ctx, id, func(l *entity.Loan) error {
		if err := l.AddInvestment(inv); err != nil {
			return err
		}
		if l.Status() == entity.StatusInvested {
			link, err := s.agreements.Generate(ctx, l)
			if err != nil {
				return fmt.Errorf("usecase: generate agreement: %w", err)
			}
			l.AttachAgreement(link)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if loan.Status() == entity.StatusInvested {
		if err := s.notifier.NotifyInvestors(ctx, loan, loan.AgreementLink()); err != nil {
			slog.Error("notify investors failed", "loan", id, "error", err)
		}
	}
	return nil
}

func (s *LoanService) GetLoan(ctx context.Context, id entity.LoanID) (LoanView, error) {
	loan, err := s.loans.FindByID(ctx, id)
	if err != nil {
		return LoanView{}, err
	}
	return LoanView{
		ID:            loan.ID(),
		BorrowerID:    loan.BorrowerID(),
		Principal:     loan.Principal(),
		Rate:          loan.Rate(),
		ROI:           loan.ROI(),
		Status:        loan.Status(),
		TotalInvested: loan.TotalInvested(),
		Investments:   loan.Investments(),
		AgreementLink: loan.AgreementLink(),
	}, nil
}
