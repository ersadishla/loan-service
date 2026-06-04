// Package inmemory implements the loan repository port with an in-memory map.
// A single RWMutex guards the store; writes hold the lock for the whole
// load-modify-save and clones are handed out so callers never touch a stored
// instance. A SQL adapter would use a transaction with SELECT ... FOR UPDATE.
package inmemory

import (
	"context"
	"sync"

	"amartha/loan-service/internal/entity"
)

type Repository struct {
	mu    sync.RWMutex
	loans map[entity.LoanID]*entity.Loan
}

func New() *Repository {
	return &Repository{loans: make(map[entity.LoanID]*entity.Loan)}
}

func (r *Repository) Create(_ context.Context, loan *entity.Loan) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.loans[loan.ID()]; ok {
		return entity.ErrLoanExists
	}
	r.loans[loan.ID()] = loan.Clone()
	return nil
}

func (r *Repository) FindByID(_ context.Context, id entity.LoanID) (*entity.Loan, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	loan, ok := r.loans[id]
	if !ok {
		return nil, entity.ErrLoanNotFound
	}
	return loan.Clone(), nil
}

// Update loads, mutates, and stores a loan atomically. The mutation runs on a
// clone, so a failed mutate leaves the stored loan untouched.
func (r *Repository) Update(_ context.Context, id entity.LoanID, mutate func(*entity.Loan) error) (*entity.Loan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.loans[id]
	if !ok {
		return nil, entity.ErrLoanNotFound
	}
	working := current.Clone()
	if err := mutate(working); err != nil {
		return nil, err
	}
	r.loans[id] = working
	return working.Clone(), nil
}
