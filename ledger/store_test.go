package ledger

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		v     Validatable
		valid bool
	}{
		{"ok", Transaction{Amount: 1, Category: "food", Date: "2024-02-29"}, true},
		{"zero", Transaction{Category: "food", Date: "2024-01-01"}, false},
		{"negative", Transaction{Amount: -1, Category: "food", Date: "2024-01-01"}, false},
		{"blank", Transaction{Amount: 1, Category: " ", Date: "2024-01-01"}, false},
		{"date", Transaction{Amount: 1, Category: "food", Date: "2025-02-29"}, false},
		{"budget", Budget{Category: "food", Limit: 10}, true}, {"limit", Budget{Category: "food", Limit: 0}, false}, {"negative_limit", Budget{Category: "food", Limit: -1}, false}, {"category", Budget{Category: "", Limit: 10}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := CheckValid(tc.v); (err == nil) != tc.valid {
				t.Fatalf("validation: %v", err)
			}
		})
	}
}
func TestBudget(t *testing.T) {
	s := New()
	if err := s.LoadBudgets(strings.NewReader(`[{"category":"food","limit":100}]`)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"[", "null", "[] []", `[{"category":"food","limit":99},{}]`} {
		if s.LoadBudgets(strings.NewReader(bad)) == nil {
			t.Fatal(bad)
		}
	}
	if s.ListBudgets()[0].Limit != 10000 {
		t.Fatal("partial load")
	}
	for _, tc := range []struct {
		amount Money
		want   error
	}{{6000, nil}, {4100, ErrBudgetExceeded}, {4000, nil}} {
		_, err := s.AddTransaction(Transaction{Amount: tc.amount, Category: "food", Date: "2026-01-01"})
		if !errors.Is(err, tc.want) {
			t.Fatalf("amount %d: %v", tc.amount, err)
		}
	}
	if len(s.ListTransactions()) != 2 {
		t.Fatal("unexpected transaction count")
	}
}
func TestConcurrentLimit(t *testing.T) {
	s := New()
	if err := s.SetBudget(Budget{Category: "food", Limit: 10}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.AddTransaction(Transaction{Amount: 1, Category: "food", Date: "2026-01-01"})
			if err != nil && !errors.Is(err, ErrBudgetExceeded) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := len(s.ListTransactions()); n != 10 {
		t.Fatal(n)
	}
}
