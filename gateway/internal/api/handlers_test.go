package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/artparve/go-finance/ledger"
	"github.com/artparve/go-finance/ledger/domain"
)

func TestAPI(t *testing.T) {
	h := New(memoryLedger{ledger.New()})
	const b = `{"category":"food","limit":100}`
	const tx = `{"category":"food","amount":70,"date":"2026-01-01"}`
	const saved = `{"id":1,"category":"food","amount":70,"date":"2026-01-01","description":""}`
	for _, tc := range []struct {
		name, path, body string
		status           int
		want             string
	}{
		{"empty", "transactions", "", 200, "[]"},
		{"bad_json", "budgets", "{", 400, ""},
		{"invalid", "budgets", `{"category":"food","limit":0}`, 400, ""},
		{"create", "budgets", b, 201, b},
		{"list", "budgets", "", 200, "[" + b + "]"},
		{"bad_tx", "transactions", "{", 400, ""},
		{"bad_fields", "transactions", "{}", 400, ""},
		{"trailing", "transactions", tx + "{}", 400, ""},
		{"spend", "transactions", tx, 201, saved},
		{"exceeded", "transactions", tx, 409, `{"error":"budget exceeded"}`},
		{"unchanged", "transactions", "", 200, "[" + saved + "]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method := "GET"
			if tc.body != "" {
				method = "POST"
			}
			r := httptest.NewRequest(method, "/api/"+tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
			}
			var got, want any
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				obj, ok := got.(map[string]any)
				if !ok || obj["error"] == nil {
					t.Fatal(got)
				}
				return
			}
			if json.Unmarshal([]byte(tc.want), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}

func TestPing(t *testing.T) {
	w := httptest.NewRecorder()
	New(memoryLedger{ledger.New()}).ServeHTTP(w, httptest.NewRequest("GET", "/ping", nil))
	if w.Code != 200 || w.Body.String() != "pong" {
		t.Fatal(w.Body)
	}
}

type memoryLedger struct{ store *ledger.Store }

func (m memoryLedger) AddTransaction(_ context.Context, expense ledger.Transaction) (ledger.Transaction, error) {
	return m.store.AddTransaction(expense)
}

func (m memoryLedger) ListTransactions(context.Context) ([]ledger.Transaction, error) {
	return m.store.ListTransactions(), nil
}

func (m memoryLedger) SetBudget(_ context.Context, b ledger.Budget) error {
	return m.store.SetBudget(b)
}

func (m memoryLedger) ListBudgets(context.Context) ([]ledger.Budget, error) {
	return m.store.ListBudgets(), nil
}

func (m memoryLedger) GetReportSummary(context.Context, string, string) (map[string]ledger.Money, error) {
	panic("unexpected report call")
}

func TestReportTimeout(t *testing.T) {
	handler := WithTimeout(slowReport{memoryLedger{ledger.New()}}, time.Millisecond)
	request := httptest.NewRequest("GET", "/api/reports/summary?from=2026-01-01&to=2026-01-31", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 504 || response.Body.String() != "{\"error\":\"request timed out\"}\n" {
		t.Fatalf("unexpected timeout response: %d %q", response.Code, response.Body.String())
	}
}

type slowReport struct{ memoryLedger }

func (slowReport) GetReportSummary(ctx context.Context, _, _ string) (map[string]ledger.Money, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (m memoryLedger) ImportTransactions(_ context.Context, rows []ledger.Transaction, _ int) (domain.BulkResult, error) {
	out := domain.BulkResult{Errors: []domain.ImportError{}}
	for i, row := range rows {
		if _, err := m.store.AddTransaction(row); err != nil {
			out.Rejected++
			out.Errors = append(out.Errors, domain.ImportError{Index: i, Error: err.Error()})
		} else {
			out.Accepted++
		}
	}
	return out, nil
}
