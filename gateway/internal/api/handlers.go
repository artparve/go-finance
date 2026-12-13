package api

import (
	"encoding/json"
	"errors"
	"github.com/artparve/go-finance/ledger"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type CreateTransactionRequest struct {
	Amount      ledger.Money `json:"amount"`
	Category    string       `json:"category"`
	Description string       `json:"description"`
	Date        string       `json:"date"`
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
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("pong")) })
	mux.HandleFunc("GET /api/budgets", func(w http.ResponseWriter, r *http.Request) {
		out := []BudgetResponse{}
		budgets, err := s.ListBudgets(r.Context())
		if err != nil {
			fail(w, 500, "internal error")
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
			fail(w, 500, "internal error")
			return
		}
		send(w, 201, BudgetResponse(b))
	})
	mux.HandleFunc("GET /api/transactions", func(w http.ResponseWriter, r *http.Request) {
		out := []TransactionResponse{}
		transactions, err := s.ListTransactions(r.Context())
		if err != nil {
			fail(w, 500, "internal error")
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
		tx := ledger.Transaction{Amount: req.Amount, Category: strings.TrimSpace(req.Category), Description: req.Description, Date: req.Date}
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
			fail(w, 500, "internal error")
			return
		}
		send(w, 201, response(saved))
	})
	mux.HandleFunc("GET /api/reports/summary", func(w http.ResponseWriter, r *http.Request) {
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		start, startErr := time.Parse(time.DateOnly, from)
		end, endErr := time.Parse(time.DateOnly, to)
		if startErr != nil || endErr != nil || start.After(end) {
			fail(w, 400, "expected from and to in YYYY-MM-DD order")
			return
		}
		totals, err := s.GetReportSummary(r.Context(), from, to)
		if err != nil {
			fail(w, 500, "internal error")
			return
		}
		send(w, 200, totals)
	})
	return logging(mux)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start)) }()
		next.ServeHTTP(w, r)
	})
}
