// Command demo runs a loan through its full lifecycle and prints each step.
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"amartha/loan-service/internal/agreement"
	"amartha/loan-service/internal/entity"
	"amartha/loan-service/internal/notifier"
	"amartha/loan-service/internal/repository/inmemory"
	"amartha/loan-service/internal/usecase"
)

func main() {
	ctx := context.Background()
	svc := usecase.NewLoanService(inmemory.New(), agreement.New(""), notifier.New())

	const id entity.LoanID = "L-100"
	now := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

	must(svc.CreateLoan(ctx, id, "B-1", entity.Rupiah(5_000_000),
		decimal.RequireFromString("0.10"), decimal.RequireFromString("0.05")))
	fmt.Printf("created  : status=%s\n", view(ctx, svc, id).Status)

	must(svc.Approve(ctx, id, entity.Approval{
		ValidatorEmployeeID: "EMP-1", ProofPictureURL: "https://files/p.jpg", Date: now,
	}))
	fmt.Printf("approved : status=%s\n", view(ctx, svc, id).Status)

	// Two investors fund the loan; the second completes it.
	must(svc.AddInvestment(ctx, id, entity.Investment{InvestorID: "I-1", Amount: entity.Rupiah(3_000_000)}))
	fmt.Printf("invest 1 : status=%s total=%s\n", view(ctx, svc, id).Status, view(ctx, svc, id).TotalInvested)

	must(svc.AddInvestment(ctx, id, entity.Investment{InvestorID: "I-2", Amount: entity.Rupiah(2_000_000)}))
	fmt.Printf("invest 2 : status=%s total=%s\n", view(ctx, svc, id).Status, view(ctx, svc, id).TotalInvested)

	must(svc.Disburse(ctx, id, entity.Disbursement{
		SignedAgreementURL: "https://files/signed.pdf", FieldOfficerEmployeeID: "OFF-1", Date: now,
	}))
	fmt.Printf("disbursed: status=%s\n", view(ctx, svc, id).Status)
}

func view(ctx context.Context, svc *usecase.LoanService, id entity.LoanID) usecase.LoanView {
	v, err := svc.GetLoan(ctx, id)
	must(err)
	return v
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
