package ledger

import (
	"context"

	"github.com/artparve/go-finance/ledger/domain"
)

// Service is the application API used by Gateway.
type Service interface {
	AddTransaction(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	SetBudget(context.Context, Budget) error
	ImportTransactions(context.Context, []Transaction, int) (domain.BulkResult, error)
	ListBudgets(context.Context) ([]Budget, error)
	GetReportSummary(context.Context, string, string) (map[string]Money, error)
}

type Budget = domain.Budget
type Money = domain.Money
type Transaction = domain.Transaction
type Validatable = domain.Validatable

var ErrBudgetExceeded = domain.ErrBudgetExceeded

func CheckValid(v Validatable) error {
	return domain.CheckValid(v)
}

func WithAccount(ctx context.Context, account string) context.Context {
	return domain.WithAccount(ctx, account)
}
