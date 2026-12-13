package ledger

import (
	"context"

	"github.com/artparve/go-finance/ledger/domain"
)

type Service = domain.Service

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
