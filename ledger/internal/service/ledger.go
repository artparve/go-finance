package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/artparve/go-finance/ledger/domain"
)

type Ledger struct {
	repository domain.Repository
	cache      domain.ReportCache
}

func New(repository domain.Repository, cache domain.ReportCache) *Ledger {
	return &Ledger{repository: repository, cache: cache}
}

func (l *Ledger) SetBudget(ctx context.Context, budget domain.Budget) error {
	budget.Category = strings.TrimSpace(budget.Category)
	if err := budget.Validate(); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	return l.repository.WithinCategory(ctx, budget.Category, func(repo domain.CategoryRepository) error {
		return repo.UpsertBudget(ctx, budget)
	})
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
	return l.repository.ListBudgets(ctx)
}

func (l *Ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return l.repository.ListTransactions(ctx)
}

func (l *Ledger) GetReportSummary(ctx context.Context, from, to string) (map[string]domain.Money, error) {
	revision, err := l.repository.Revision(ctx)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("report:summary:%q:%d:%s:%s", domain.Account(ctx), revision, from, to)
	if value, ok := l.cache.Get(ctx, key); ok {
		slog.Info("report cache hit")
		return value, nil
	}
	slog.Info("report cache miss")
	totals, err := l.repository.Totals(ctx, from, to)
	if err == nil {
		l.cache.Set(ctx, key, totals)
	}
	return totals, err
}
