package entity

import (
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

var (
	ErrInvalidTransition          = errors.New("entity: invalid loan state transition")
	ErrIncompleteApproval         = errors.New("entity: approval is missing required fields")
	ErrIncompleteDisbursement     = errors.New("entity: disbursement is missing required fields")
	ErrInvalidInvestment          = errors.New("entity: investment is invalid")
	ErrInvestmentExceedsPrincipal = errors.New("entity: total investment exceeds principal")
	ErrLoanNotFound               = errors.New("entity: loan not found")
	ErrLoanExists                 = errors.New("entity: loan already exists")
	ErrInvalidLoan                = errors.New("entity: invalid loan parameters")
)

// Status is the loan's position in its lifecycle.
// proposed -> approved -> invested -> disbursed (forward only).
type Status string

const (
	StatusProposed  Status = "proposed"
	StatusApproved  Status = "approved"
	StatusInvested  Status = "invested"
	StatusDisbursed Status = "disbursed"
)

type LoanID string

type Approval struct {
	ValidatorEmployeeID string
	ProofPictureURL     string
	Date                time.Time
}

type Investment struct {
	InvestorID string
	Amount     Money
}

type Disbursement struct {
	SignedAgreementURL     string
	FieldOfficerEmployeeID string
	Date                   time.Time
}

// Loan is the aggregate root. State changes only happen through its methods,
// which enforce the lifecycle invariants.
type Loan struct {
	id            LoanID
	borrowerID    string
	principal     Money
	rate          decimal.Decimal // total interest the borrower pays
	roi           decimal.Decimal // return investors receive
	status        Status
	approval      *Approval
	investments   []Investment
	disbursement  *Disbursement
	agreementLink string
}

// NewLoan creates a loan in the proposed state. It validates the construction
// invariants here so an invalid Loan can't be built. (ID format/addressability
// is an application concern and is checked there, not in the aggregate.)
func NewLoan(id LoanID, borrowerID string, principal Money, rate, roi decimal.Decimal) (*Loan, error) {
	switch {
	case id == "":
		return nil, fmt.Errorf("%w: id must not be empty", ErrInvalidLoan)
	case borrowerID == "":
		return nil, fmt.Errorf("%w: borrower id must not be empty", ErrInvalidLoan)
	case principal.Decimal().Sign() <= 0:
		return nil, fmt.Errorf("%w: principal must be positive", ErrInvalidLoan)
	case !principal.Decimal().IsInteger():
		return nil, fmt.Errorf("%w: principal must be a whole rupiah amount", ErrInvalidLoan)
	case rate.Sign() < 0:
		return nil, fmt.Errorf("%w: rate must not be negative", ErrInvalidLoan)
	case roi.Sign() < 0:
		return nil, fmt.Errorf("%w: roi must not be negative", ErrInvalidLoan)
	}
	return &Loan{
		id:         id,
		borrowerID: borrowerID,
		principal:  principal,
		rate:       rate,
		roi:        roi,
		status:     StatusProposed,
	}, nil
}

func (l *Loan) ID() LoanID            { return l.id }
func (l *Loan) BorrowerID() string    { return l.borrowerID }
func (l *Loan) Principal() Money      { return l.principal }
func (l *Loan) Rate() decimal.Decimal { return l.rate }
func (l *Loan) ROI() decimal.Decimal  { return l.roi }
func (l *Loan) Status() Status        { return l.status }
func (l *Loan) AgreementLink() string { return l.agreementLink }

// Investments returns a copy so callers can't mutate the aggregate's slice.
func (l *Loan) Investments() []Investment {
	out := make([]Investment, len(l.investments))
	copy(out, l.investments)
	return out
}

func (l *Loan) TotalInvested() Money {
	sum := Rupiah(0)
	for _, inv := range l.investments {
		sum = sum.Add(inv.Amount)
	}
	return sum
}

// Approve moves a proposed loan to approved.
func (l *Loan) Approve(a Approval) error {
	if l.status != StatusProposed {
		return ErrInvalidTransition
	}
	if a.ValidatorEmployeeID == "" || a.ProofPictureURL == "" || a.Date.IsZero() {
		return ErrIncompleteApproval
	}
	l.approval = &a
	l.status = StatusApproved
	return nil
}

// AddInvestment records a contribution on an approved loan and flips the status
// to invested once the funded total reaches the principal. The total can never
// exceed the principal. Investors fund in whole rupiah.
func (l *Loan) AddInvestment(inv Investment) error {
	if l.status != StatusApproved {
		return ErrInvalidTransition
	}
	if inv.InvestorID == "" || inv.Amount.Decimal().Sign() <= 0 || !inv.Amount.Decimal().IsInteger() {
		return ErrInvalidInvestment
	}
	if l.TotalInvested().Add(inv.Amount).GreaterThan(l.principal) {
		return ErrInvestmentExceedsPrincipal
	}
	l.investments = append(l.investments, inv)
	if l.TotalInvested().Equal(l.principal) {
		l.status = StatusInvested
	}
	return nil
}

// AttachAgreement stores the generated agreement-letter link.
func (l *Loan) AttachAgreement(link string) { l.agreementLink = link }

// Disburse moves an invested loan to disbursed.
func (l *Loan) Disburse(d Disbursement) error {
	if l.status != StatusInvested {
		return ErrInvalidTransition
	}
	if d.SignedAgreementURL == "" || d.FieldOfficerEmployeeID == "" || d.Date.IsZero() {
		return ErrIncompleteDisbursement
	}
	l.disbursement = &d
	l.status = StatusDisbursed
	return nil
}

// Clone returns a deep copy. The repository hands out clones so callers never
// share a mutable instance with the store.
func (l *Loan) Clone() *Loan {
	c := *l
	if l.investments != nil {
		c.investments = make([]Investment, len(l.investments))
		copy(c.investments, l.investments)
	}
	if l.approval != nil {
		a := *l.approval
		c.approval = &a
	}
	if l.disbursement != nil {
		d := *l.disbursement
		c.disbursement = &d
	}
	return &c
}
