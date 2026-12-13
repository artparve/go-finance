package domain

import "context"

// Service is the application API used by transports.
type Service interface {
	AddTransaction(context.Context, Transaction) (Transaction, error)
	ListTransactions(context.Context) ([]Transaction, error)
	SetBudget(context.Context, Budget) error
	ListBudgets(context.Context) ([]Budget, error)
	GetReportSummary(context.Context, string, string) (map[string]Money, error)
	ImportTransactions(context.Context, []Transaction, int) (BulkResult, error)
}
