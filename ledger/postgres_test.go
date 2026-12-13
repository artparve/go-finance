package ledger

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func TestPostgresIntegration(t *testing.T) {
	if os.Getenv("FINANCE_INTEGRATION_TEST") != "1" {
		t.Skip("requires a migrated PostgreSQL instance and Redis")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = WithAccount(ctx, time.Now().UTC().Format(time.RFC3339Nano))
	store, closeStore, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStore()

	const category = "food"
	for _, limit := range []Money{999, 1000} {
		if err := store.SetBudget(ctx, Budget{Category: category, Limit: limit}); err != nil {
			t.Fatal(err)
		}
	}
	budgets, err := store.ListBudgets(ctx)
	if err != nil || len(budgets) != 1 || budgets[0].Limit != 1000 {
		t.Fatalf("budget upsert: %v, %v", budgets, err)
	}

	var group sync.WaitGroup
	for range 24 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := store.AddTransaction(ctx, Transaction{Amount: 125, Category: category, Date: "2026-01-02"})
			if err != nil && !errors.Is(err, ErrBudgetExceeded) {
				t.Errorf("add transaction: %v", err)
			}
		}()
	}
	group.Wait()

	reopened, closeReopened, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeReopened()
	expenses, err := reopened.ListTransactions(ctx)
	if err != nil || len(expenses) != 8 {
		t.Fatalf("expected 8 persisted expenses, got %d: %v", len(expenses), err)
	}

	for range 2 {
		report, err := reopened.GetReportSummary(ctx, "2026-01-01", "2026-01-31")
		if err != nil || report[category] != 1000 {
			t.Fatalf("report: %v, %v", report, err)
		}
	}
	if _, err := reopened.AddTransaction(ctx, Transaction{Amount: 75, Category: "books", Date: "2026-01-02"}); err != nil {
		t.Fatal(err)
	}
	report, err := reopened.GetReportSummary(ctx, "2026-01-01", "2026-01-31")
	if err != nil || report["books"] != 75 {
		t.Fatalf("expected fresh report after a new expense: %v, %v", report, err)
	}
	batch := []Transaction{
		{Amount: 25, Category: "books", Date: "2026-01-03"},
		{Amount: -1, Category: "books", Date: "2026-01-03"},
		{Amount: 25, Category: "food", Date: "2026-01-03"},
	}
	result, err := reopened.ImportTransactions(ctx, batch, 3)
	if err != nil || result.Accepted != 1 || result.Rejected != 2 || len(result.Errors) != 2 || result.Errors[0].Index != 1 || result.Errors[1].Index != 2 {
		t.Fatalf("unexpected batch result: %+v, %v", result, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	result, err = reopened.ImportTransactions(canceled, batch, 2)
	if !errors.Is(err, context.Canceled) || result.Accepted != 0 || result.Rejected != 0 {
		t.Fatalf("unexpected canceled batch result: %+v, %v", result, err)
	}

}
