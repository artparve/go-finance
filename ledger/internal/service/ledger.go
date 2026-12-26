package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/artparve/go-finance/ledger/domain"
)

type Ledger struct {
	repository  domain.Repository
	cache       domain.ReportCache
	budgetCache domain.BudgetCache
}

func New(repository domain.Repository, cache domain.ReportCache, budgetCache domain.BudgetCache) *Ledger {
	return &Ledger{repository: repository, cache: cache, budgetCache: budgetCache}
}

func (l *Ledger) SetBudget(ctx context.Context, budget domain.Budget) error {
	budget.Category = strings.TrimSpace(budget.Category)
	if err := budget.Validate(); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	err := l.repository.WithinCategory(ctx, budget.Category, func(repo domain.CategoryRepository) error {
		return repo.UpsertBudget(ctx, budget)
	})
	if err != nil {
		return err
	}
	l.budgetCache.Delete(ctx)
	return nil
}

func (l *Ledger) AddTransaction(ctx context.Context, expense domain.Transaction) (domain.Transaction, error) {
	expense.Category = strings.TrimSpace(expense.Category)
	if err := expense.Validate(); err != nil {
		return domain.Transaction{}, fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	var saved domain.Transaction
	err := l.repository.WithinCategory(ctx, expense.Category, func(repo domain.CategoryRepository) error {
		budget, found, err := repo.Budget(ctx, expense.Category)
		if err != nil {
			return err
		}
		if found {
			spent, err := repo.Spent(ctx, expense.Category)
			if err != nil {
				return err
			}
			if expense.Amount > budget.Limit-spent {
				return domain.ErrBudgetExceeded
			}
		}
		saved, err = repo.InsertExpense(ctx, expense)
		return err
	})
	return saved, err
}

func (l *Ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	// The revision guards against a concurrent cache refill after SetBudget deletes the key.
	revision, err := l.repository.Revision(ctx)
	if err != nil {
		return nil, err
	}
	cached, cacheErr := l.budgetCache.Get(ctx, revision)
	if cached != nil {
		return cached, ctx.Err()
	}
	budgets, err := l.repository.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}
	if cacheErr == nil {
		l.budgetCache.Set(ctx, revision, budgets)
	}
	return budgets, nil
}

func (l *Ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return l.repository.ListTransactions(ctx)
}
