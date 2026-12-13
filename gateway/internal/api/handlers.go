package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/artparve/go-finance/ledger"
	"github.com/artparve/go-finance/ledger/domain"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type CreateTransactionRequest struct {
	Amount      ledger.Money `json:"amount"`
	Category    string       `json:"category"`
	Description string       `json:"description"`
	Date        string       `json:"date"`
}

func (r CreateTransactionRequest) transaction() ledger.Transaction {
	return ledger.Transaction{Amount: r.Amount, Category: strings.TrimSpace(r.Category), Description: r.Description, Date: r.Date}
}

type TransactionResponse struct {
	ID int `json:"id"`
	CreateTransactionRequest
}
type CreateBudgetRequest struct {
	Category string       `json:"category"`
	Limit    ledger.Money `json:"limit"`
}
type BudgetResponse CreateBudgetRequest

func response(t ledger.Transaction) TransactionResponse {
	return TransactionResponse{t.ID, CreateTransactionRequest{t.Amount, t.Category, t.Description, t.Date}}
}
func send(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid JSON")
		return false
	}
	return true
}
func New(s ledger.Service) http.Handler {
	return WithTimeout(s, 2*time.Second)
}

func WithTimeout(s ledger.Service, limit time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("pong")) })
	mux.HandleFunc("GET /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		out := []BudgetResponse{}
		budgets, err := s.ListBudgets(r.Context())
		if err != nil {
			serviceError(w, err)
			return
		}
		for _, b := range budgets {
			out = append(out, BudgetResponse(b))
		}
		send(w, 200, out)
	})
	mux.HandleFunc("POST /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		var req CreateBudgetRequest
		if !decode(w, r, &req) {
			return
		}
		b := ledger.Budget(req)
		b.Category = strings.TrimSpace(b.Category)
		if err := b.Validate(); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if err := s.SetBudget(r.Context(), b); err != nil {
			serviceError(w, err)
			return
		}
		send(w, 201, BudgetResponse(b))
	})
	mux.HandleFunc("GET /api/transactions", func(w http.ResponseWriter, r *http.Request) {
		out := []TransactionResponse{}
		transactions, err := s.ListTransactions(r.Context())
		if err != nil {
			serviceError(w, err)
			return
		}
		for _, t := range transactions {
			out = append(out, response(t))
		}
		send(w, 200, out)
	})
	mux.HandleFunc("POST /api/transactions", func(w http.ResponseWriter, r *http.Request) {
		var req CreateTransactionRequest
		if !decode(w, r, &req) {
			return
		}
		tx := req.transaction()
		if err := tx.Validate(); err != nil {
			fail(w, 400, err.Error())
			return
		}
		saved, err := s.AddTransaction(r.Context(), tx)
		if errors.Is(err, ledger.ErrBudgetExceeded) {
			fail(w, 409, err.Error())
			return
		}
		if err != nil {
			serviceError(w, err)
			return
		}
		send(w, 201, response(saved))
	})
	mux.HandleFunc("GET /api/reports/summary", func(w http.ResponseWriter, r *http.Request) {
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		totals, err := s.GetReportSummary(r.Context(), from, to)
		if err != nil {
			serviceError(w, err)
			return
		}
		send(w, 200, totals)
	})
	mux.HandleFunc("POST /api/transactions/bulk", func(w http.ResponseWriter, r *http.Request) {
		workers := 4
		if raw := r.URL.Query().Get("workers"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 || value > domain.MaxImportWorkers {
				fail(w, 400, "workers must be between 1 and 16")
				return
			}
			workers = value
		}
		var payload []CreateTransactionRequest
		if !decode(w, r, &payload) {
			return
		}
		if payload == nil || len(payload) > domain.MaxImportRows {
			fail(w, 400, "expected an array with at most 1000 transactions")
			return
		}
		expenses := make([]ledger.Transaction, len(payload))
		for i, row := range payload {
			expenses[i] = row.transaction()
		}
		result, err := s.ImportTransactions(r.Context(), expenses, workers)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			send(w, http.StatusGatewayTimeout, map[string]any{"error": "request timed out", "result": result})
			return
		}
		if err != nil {
			serviceError(w, err)
			return
		}
		send(w, http.StatusOK, result)
	})
	return logging(requestTimeout(mux, limit))
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start)) }()
		next.ServeHTTP(w, r)
	})
}

func requestTimeout(next http.Handler, limit time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func serviceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		fail(w, http.StatusGatewayTimeout, "request timed out")
	case errors.Is(err, domain.ErrInvalidInput):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		log.Printf("Ledger request failed: %v", err)
		fail(w, http.StatusInternalServerError, "internal error")
	}
}
