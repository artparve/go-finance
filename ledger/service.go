package ledger

import "context"

// Service is the application API used by Gateway.
type Service interface {
	AddTransaction(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	SetBudget(context.Context, Budget) error
	ListBudgets(context.Context) ([]Budget, error)
	GetReportSummary(context.Context, string, string) (map[string]Money, error)
}

type accountContextKey struct{}

func WithAccount(ctx context.Context, account string) context.Context {
	return context.WithValue(ctx, accountContextKey{}, account)
}

func Account(ctx context.Context) string {
	account, _ := ctx.Value(accountContextKey{}).(string)
	return account
}
