// Package notifier is a log-only NotificationSender. In production it would send
// an email per investor; here it just logs the intent.
package notifier

import (
	"context"
	"log/slog"

	"amartha/loan-service/internal/entity"
)

type Logger struct{}

func New() Logger { return Logger{} }

func (Logger) NotifyInvestors(_ context.Context, loan *entity.Loan, agreementLink string) error {
	slog.Info("notifying investors of fully-funded loan",
		"loan", loan.ID(),
		"investors", len(loan.Investments()),
		"agreement", agreementLink,
	)
	return nil
}
