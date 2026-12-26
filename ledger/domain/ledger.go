package domain

import (
	"context"
	"errors"
)

var (
	ErrBudgetExceeded = errors.New("budget exceeded")
	ErrInvalidInput   = errors.New("invalid input")
)

type Budget struct {
	Category string `json:"category"`
	Limit    Money  `json:"limit"`
}

type Transaction struct {
	ID                          int
	Amount                      Money
	Category, Description, Date string
}

type BudgetRepository interface {
	Budget(context.Context, string) (Budget, bool, error)
	UpsertBudget(context.Context, Budget) error
	ListBudgets(context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	InsertExpense(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	Spent(context.Context, string) (Money, error)
}

type CategoryRepository interface {
	BudgetRepository
	ExpenseRepository
}

type Repository interface {
	CategoryRepository
	WithinCategory(context.Context, string, func(CategoryRepository) error) error
	Revision(context.Context) (int64, error)
	Categories(context.Context, Period) ([]string, error)
	CategoryTotal(context.Context, Period, string) (Money, error)
}

type ReportCache interface {
	// Get returns a nil value and nil error on a cache miss.
	Get(context.Context, string) (map[string]Money, error)
	Set(context.Context, string, map[string]Money)
}

type BudgetCache interface {
	// Get returns a nil value and nil error on a cache miss.
	Get(ctx context.Context, revision int64) ([]Budget, error)
	Set(ctx context.Context, revision int64, budgets []Budget)
	Delete(ctx context.Context)
}

type accountContextKey struct{}

func WithAccount(ctx context.Context, account string) context.Context {
	return context.WithValue(ctx, accountContextKey{}, account)
}

func Account(ctx context.Context) string {
	account, _ := ctx.Value(accountContextKey{}).(string)
	return account
}
