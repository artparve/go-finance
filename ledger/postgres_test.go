package ledger

import (
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/artparve/go-finance/ledger/internal/cachemetrics"
	"github.com/redis/go-redis/v9"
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

	hits := metricValue(cachemetrics.Report, "hits")
	misses := metricValue(cachemetrics.Report, "misses")
	for range 2 {
		report, err := reopened.GetReportSummary(ctx, "2026-01-01", "2026-01-31")
		if err != nil || report[category] != 1000 {
			t.Fatalf("report: %v, %v", report, err)
		}
	}
	checkMetricDelta(t, cachemetrics.Report, "hits", hits, 1)
	checkMetricDelta(t, cachemetrics.Report, "misses", misses, 1)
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

func TestBudgetCacheIntegration(t *testing.T) {
	if os.Getenv("FINANCE_INTEGRATION_TEST") != "1" {
		t.Skip("requires a migrated PostgreSQL instance and Redis")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, closeStore, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStore()

	db, err := strconv.Atoi(env("REDIS_DB", "0"))
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{
		Addr:     env("REDIS_ADDR", "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       db,
	})
	defer client.Close()

	owner := "budget-cache-test:" + time.Now().UTC().Format(time.RFC3339Nano)
	first, second := WithAccount(ctx, owner), WithAccount(ctx, owner+":other")
	firstKey, secondKey := "budgets:all:"+owner, "budgets:all:"+owner+":other"
	const category = "food"
	if err := store.SetBudget(first, Budget{Category: category, Limit: 999}); err != nil {
		t.Fatal(err)
	}
	checkBudget := func(ctx context.Context, limit Money) {
		t.Helper()
		budgets, err := store.ListBudgets(ctx)
		if err != nil || len(budgets) != 1 || budgets[0] != (Budget{Category: category, Limit: limit}) {
			t.Fatalf("want budget %s with limit %s, got %v: %v", category, limit, budgets, err)
		}
	}
	hits := metricValue(cachemetrics.Budget, "hits")
	misses := metricValue(cachemetrics.Budget, "misses")
	checkBudget(first, 999)
	checkMetricDelta(t, cachemetrics.Budget, "misses", misses, 1)
	if ttl, err := client.PTTL(ctx, firstKey).Result(); err != nil || ttl <= 25*time.Second || ttl > 30*time.Second {
		t.Fatalf("want TTL of 30 seconds, got %s: %v", ttl, err)
	}
	stale, err := client.Get(ctx, firstKey).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Expire(ctx, firstKey, 10*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	checkBudget(first, 999)
	checkMetricDelta(t, cachemetrics.Budget, "hits", hits, 1)
	if ttl, err := client.PTTL(ctx, firstKey).Result(); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("cache hit should preserve TTL, got %s: %v", ttl, err)
	}

	budgets, err := store.ListBudgets(second)
	if err != nil || budgets == nil || len(budgets) != 0 {
		t.Fatalf("other account should have an empty list: %v, %v", budgets, err)
	}
	if err := store.SetBudget(first, Budget{Category: category, Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	if err := client.Get(ctx, firstKey).Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("SetBudget should delete the first account's cache entry, got %v", err)
	}
	if err := client.Get(ctx, secondKey).Err(); err != nil {
		t.Fatalf("other account's cache entry should still exist: %v", err)
	}
	checkBudget(first, 1000)

	// A reader that missed before the update may refill Redis with an old snapshot.
	if err := client.Set(ctx, firstKey, stale, 30*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	misses = metricValue(cachemetrics.Budget, "misses")
	checkBudget(first, 1000)
	checkMetricDelta(t, cachemetrics.Budget, "misses", misses, 1)
}
