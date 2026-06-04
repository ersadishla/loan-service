package entity

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

var testDate = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

func rate(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// newProposed builds a fresh loan in the proposed state.
func newProposed() *Loan {
	l, err := NewLoan("L-100", "B-1", Rupiah(5_000_000), rate("0.10"), rate("0.05"))
	if err != nil {
		panic(err)
	}
	return l
}

func TestNewLoanRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name      string
		id        LoanID
		borrower  string
		principal Money
		rate, roi decimal.Decimal
	}{
		{"empty id", "", "B", Rupiah(1), rate("0.1"), rate("0.05")},
		{"empty borrower", "L", "", Rupiah(1), rate("0.1"), rate("0.05")},
		{"zero principal", "L", "B", Rupiah(0), rate("0.1"), rate("0.05")},
		{"negative principal", "L", "B", Rupiah(-1), rate("0.1"), rate("0.05")},
		{"fractional principal", "L", "B", NewMoney(rate("100.5")), rate("0.1"), rate("0.05")},
		{"negative rate", "L", "B", Rupiah(1), rate("-0.1"), rate("0.05")},
		{"negative roi", "L", "B", Rupiah(1), rate("0.1"), rate("-0.05")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewLoan(c.id, c.borrower, c.principal, c.rate, c.roi); !errors.Is(err, ErrInvalidLoan) {
				t.Fatalf("err = %v, want ErrInvalidLoan", err)
			}
		})
	}
}

func TestNewLoanAcceptsValidInput(t *testing.T) {
	if _, err := NewLoan("L-1", "B-1", Rupiah(5_000_000), rate("0.10"), rate("0.05")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func validApproval() Approval {
	return Approval{ValidatorEmployeeID: "EMP-1", ProofPictureURL: "https://x/p.jpg", Date: testDate}
}

// newApproved builds a loan already moved to approved.
func newApproved(t *testing.T) *Loan {
	t.Helper()
	l := newProposed()
	if err := l.Approve(validApproval()); err != nil {
		t.Fatalf("approve: %v", err)
	}
	return l
}

func TestNewLoanStartsProposed(t *testing.T) {
	l := newProposed()
	if l.Status() != StatusProposed {
		t.Fatalf("status = %q, want proposed", l.Status())
	}
}

func TestApprove(t *testing.T) {
	l := newProposed()
	if err := l.Approve(validApproval()); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if l.Status() != StatusApproved {
		t.Fatalf("status = %q, want approved", l.Status())
	}
}

func TestApproveRequiresCompleteData(t *testing.T) {
	cases := map[string]Approval{
		"no employee": {ProofPictureURL: "u", Date: testDate},
		"no proof":    {ValidatorEmployeeID: "E", Date: testDate},
		"no date":     {ValidatorEmployeeID: "E", ProofPictureURL: "u"},
	}
	for name, a := range cases {
		t.Run(name, func(t *testing.T) {
			if err := newProposed().Approve(a); !errors.Is(err, ErrIncompleteApproval) {
				t.Fatalf("err = %v, want ErrIncompleteApproval", err)
			}
		})
	}
}

func TestApproveOnlyFromProposed(t *testing.T) {
	l := newApproved(t)
	if err := l.Approve(validApproval()); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestAddInvestmentRequiresApproved(t *testing.T) {
	l := newProposed() // still proposed
	if err := l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(1_000_000)}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestAddInvestmentAccumulates(t *testing.T) {
	l := newApproved(t)
	if err := l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(2_000_000)}); err != nil {
		t.Fatalf("inv1: %v", err)
	}
	if l.Status() != StatusApproved {
		t.Fatalf("status = %q, want still approved after partial", l.Status())
	}
	if !l.TotalInvested().Equal(Rupiah(2_000_000)) {
		t.Fatalf("total invested = %s, want Rp2000000", l.TotalInvested())
	}
}

func TestFullyInvestedTransitionsToInvested(t *testing.T) {
	l := newApproved(t)
	_ = l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(3_000_000)})
	if err := l.AddInvestment(Investment{InvestorID: "I-2", Amount: Rupiah(2_000_000)}); err != nil {
		t.Fatalf("inv2: %v", err)
	}
	if l.Status() != StatusInvested {
		t.Fatalf("status = %q, want invested when fully funded", l.Status())
	}
}

func TestInvestmentCannotExceedPrincipal(t *testing.T) {
	l := newApproved(t)
	_ = l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(4_000_000)})
	err := l.AddInvestment(Investment{InvestorID: "I-2", Amount: Rupiah(2_000_000)}) // 4M+2M > 5M
	if !errors.Is(err, ErrInvestmentExceedsPrincipal) {
		t.Fatalf("err = %v, want ErrInvestmentExceedsPrincipal", err)
	}
}

func TestNoInvestmentAfterFullyInvested(t *testing.T) {
	l := newApproved(t)
	_ = l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(5_000_000)}) // now invested
	if err := l.AddInvestment(Investment{InvestorID: "I-2", Amount: Rupiah(1)}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestInvalidInvestmentRejected(t *testing.T) {
	l := newApproved(t)
	if err := l.AddInvestment(Investment{InvestorID: "", Amount: Rupiah(1)}); !errors.Is(err, ErrInvalidInvestment) {
		t.Fatalf("no investor: err = %v, want ErrInvalidInvestment", err)
	}
	if err := l.AddInvestment(Investment{InvestorID: "I", Amount: Rupiah(0)}); !errors.Is(err, ErrInvalidInvestment) {
		t.Fatalf("zero amount: err = %v, want ErrInvalidInvestment", err)
	}
}

func fullyInvested(t *testing.T) *Loan {
	t.Helper()
	l := newApproved(t)
	if err := l.AddInvestment(Investment{InvestorID: "I-1", Amount: Rupiah(5_000_000)}); err != nil {
		t.Fatalf("fund: %v", err)
	}
	return l
}

func validDisbursement() Disbursement {
	return Disbursement{SignedAgreementURL: "https://x/s.pdf", FieldOfficerEmployeeID: "OFF-1", Date: testDate}
}

func TestDisburse(t *testing.T) {
	l := fullyInvested(t)
	if err := l.Disburse(validDisbursement()); err != nil {
		t.Fatalf("disburse: %v", err)
	}
	if l.Status() != StatusDisbursed {
		t.Fatalf("status = %q, want disbursed", l.Status())
	}
}

func TestDisburseOnlyFromInvested(t *testing.T) {
	l := newApproved(t) // not yet invested
	if err := l.Disburse(validDisbursement()); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}

func TestDisburseRequiresCompleteData(t *testing.T) {
	l := fullyInvested(t)
	if err := l.Disburse(Disbursement{FieldOfficerEmployeeID: "O", Date: testDate}); !errors.Is(err, ErrIncompleteDisbursement) {
		t.Fatalf("err = %v, want ErrIncompleteDisbursement", err)
	}
}

func TestAttachAgreement(t *testing.T) {
	l := fullyInvested(t)
	l.AttachAgreement("https://docs/agreement.pdf")
	if l.AgreementLink() != "https://docs/agreement.pdf" {
		t.Fatalf("agreement link = %q", l.AgreementLink())
	}
}
