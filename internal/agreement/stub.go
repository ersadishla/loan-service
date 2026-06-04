// Package agreement is a stub AgreementService. In production it would render a
// PDF and upload it to storage; here it just returns a deterministic link.
package agreement

import (
	"context"
	"fmt"

	"amartha/loan-service/internal/entity"
)

type Generator struct {
	baseURL string
}

// New returns a Generator. An empty baseURL falls back to a default.
func New(baseURL string) Generator {
	if baseURL == "" {
		baseURL = "https://docs.amartha.local/agreements"
	}
	return Generator{baseURL: baseURL}
}

func (g Generator) Generate(_ context.Context, loan *entity.Loan) (string, error) {
	return fmt.Sprintf("%s/%s.pdf", g.baseURL, loan.ID()), nil
}
