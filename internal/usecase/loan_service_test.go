package usecase

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"amartha/loan-service/internal/entity"
	"amartha/loan-service/internal/repository/inmemory"
)

var testDate = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

func rate(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// fakeAgreement records calls and returns a fixed link.
type fakeAgreement struct{ calls int }

func (f *fakeAgreement) Generate(_ context.Context, l *entity.Loan) (string, error) {
	f.calls++
	return "https://docs/" + string(l.ID()) + ".pdf", nil
}

// spyNotifier records the last notification it received.
type spyNotifier struct {
	calls int
	link  string
}

func (s *spyNotifier) NotifyInvestors(_ context.Context, _ *entity.Loan, link string) error {
	s.calls++
	s.link = link
	return nil
}

type fixture struct {
	svc      *LoanService
	agree    *fakeAgreement
	notifier *spyNotifier
}

func newFixture() fixture {
	agree := &fakeAgreement{}
	notifier := &spyNotifier{}
	return fixture{
		svc:      NewLoanService(inmemory.New(), agree, notifier),
		agree:    agree,
		notifier: notifier,
	}
}

func approval() entity.Approval {
	return entity.Approval{ValidatorEmployeeID: "EMP-1", ProofPictureURL: "https://x/p.jpg", Date: testDate}
}

func createAndApprove(t *testing.T, f fixture, id entity.LoanID) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.CreateLoan(ctx, id, "B-1", entity.Rupiah(5_000_000), rate("0.10"), rate("0.05")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := f.svc.Approve(ctx, id, approval()); err != nil {
		t.Fatalf("approve: %v", err)
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		id        entity.LoanID
		borrower  string
		principal entity.Money
		rate, roi decimal.Decimal
	}{
		{"empty id", "", "B", entity.Rupiah(1), rate("0.1"), rate("0.05")},
		{"empty borrower", "L", "", entity.Rupiah(1), rate("0.1"), rate("0.05")},
		{"zero principal", "L", "B", entity.Rupiah(0), rate("0.1"), rate("0.05")},
		{"negative rate", "L", "B", entity.Rupiah(1), rate("-0.1"), rate("0.05")},
		{"negative roi", "L", "B", entity.Rupiah(1), rate("0.1"), rate("-0.05")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			if err := f.svc.CreateLoan(ctx, c.id, c.borrower, c.principal, c.rate, c.roi); !errors.Is(err, entity.ErrInvalidLoan) {
				t.Fatalf("err = %v, want ErrInvalidLoan", err)
			}
		})
	}
}

func TestCreateRejectsDuplicate(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	if err := f.svc.CreateLoan(ctx, "L-1", "B", entity.Rupiah(5_000_000), rate("0.1"), rate("0.05")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := f.svc.CreateLoan(ctx, "L-1", "B", entity.Rupiah(5_000_000), rate("0.1"), rate("0.05")); !errors.Is(err, entity.ErrLoanExists) {
		t.Fatalf("err = %v, want ErrLoanExists", err)
	}
}

func TestFullFlowGeneratesAgreementAndNotifies(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	createAndApprove(t, f, "L-1")

	// Partial funding: no agreement, no notification yet.
	if err := f.svc.AddInvestment(ctx, "L-1", entity.Investment{InvestorID: "I-1", Amount: entity.Rupiah(2_000_000)}); err != nil {
		t.Fatalf("inv1: %v", err)
	}
	if f.agree.calls != 0 || f.notifier.calls != 0 {
		t.Fatalf("agreement/notify fired early: agree=%d notify=%d", f.agree.calls, f.notifier.calls)
	}

	// Completing the funding triggers exactly one generation + notification.
	if err := f.svc.AddInvestment(ctx, "L-1", entity.Investment{InvestorID: "I-2", Amount: entity.Rupiah(3_000_000)}); err != nil {
		t.Fatalf("inv2: %v", err)
	}
	if f.agree.calls != 1 {
		t.Fatalf("agreement generated %d times, want 1", f.agree.calls)
	}
	if f.notifier.calls != 1 || f.notifier.link == "" {
		t.Fatalf("notify calls=%d link=%q, want 1 with a link", f.notifier.calls, f.notifier.link)
	}

	view, err := f.svc.GetLoan(ctx, "L-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if view.Status != entity.StatusInvested {
		t.Fatalf("status = %q, want invested", view.Status)
	}
	if view.AgreementLink == "" {
		t.Fatal("agreement link empty after fully invested")
	}
}

func TestDisburseFlow(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	createAndApprove(t, f, "L-1")
	if err := f.svc.AddInvestment(ctx, "L-1", entity.Investment{InvestorID: "I-1", Amount: entity.Rupiah(5_000_000)}); err != nil {
		t.Fatalf("fund: %v", err)
	}
	d := entity.Disbursement{SignedAgreementURL: "https://x/s.pdf", FieldOfficerEmployeeID: "OFF-1", Date: testDate}
	if err := f.svc.Disburse(ctx, "L-1", d); err != nil {
		t.Fatalf("disburse: %v", err)
	}
	view, _ := f.svc.GetLoan(ctx, "L-1")
	if view.Status != entity.StatusDisbursed {
		t.Fatalf("status = %q, want disbursed", view.Status)
	}
}

func TestTransitionsOnUnknownLoan(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	if _, err := f.svc.GetLoan(ctx, "x"); !errors.Is(err, entity.ErrLoanNotFound) {
		t.Fatalf("get: err = %v, want ErrLoanNotFound", err)
	}
	if err := f.svc.Approve(ctx, "x", approval()); !errors.Is(err, entity.ErrLoanNotFound) {
		t.Fatalf("approve: err = %v, want ErrLoanNotFound", err)
	}
}

// TestConcurrentInvestmentsRespectPrincipal hammers a single approved loan with
// many simultaneous investments. The per-loan lock must keep the invariant: the
// funded total never exceeds the principal, exactly `principal` worth succeeds,
// and the loan ends up invested. Run with -race to catch data races.
func TestConcurrentInvestmentsRespectPrincipal(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	// principal 100, 300 investors each trying to put in 1 rupiah.
	if err := f.svc.CreateLoan(ctx, "L-1", "B-1", entity.Rupiah(100), rate("0.1"), rate("0.05")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := f.svc.Approve(ctx, "L-1", approval()); err != nil {
		t.Fatalf("approve: %v", err)
	}

	const investors = 300
	var success atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < investors; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			inv := entity.Investment{InvestorID: "I-" + strconv.Itoa(i), Amount: entity.Rupiah(1)}
			if err := f.svc.AddInvestment(ctx, "L-1", inv); err == nil {
				success.Add(1)
			}
		}(i)
	}
	wg.Wait()

	if success.Load() != 100 {
		t.Fatalf("successful investments = %d, want exactly 100", success.Load())
	}
	view, _ := f.svc.GetLoan(ctx, "L-1")
	if !view.TotalInvested.Equal(entity.Rupiah(100)) {
		t.Fatalf("total invested = %s, want Rp100 (never over principal)", view.TotalInvested)
	}
	if view.Status != entity.StatusInvested {
		t.Fatalf("status = %q, want invested", view.Status)
	}
}

func TestApproveInvalidTransitionPropagates(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	createAndApprove(t, f, "L-1")
	if err := f.svc.Approve(ctx, "L-1", approval()); !errors.Is(err, entity.ErrInvalidTransition) {
		t.Fatalf("err = %v, want ErrInvalidTransition", err)
	}
}
