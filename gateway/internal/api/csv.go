package api

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/artparve/go-finance/ledger/domain"
)

var csvHeader = []string{"amount", "category", "description", "date"}

func exportCSV(s domain.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.ListTransactions(r.Context())
		if err != nil {
			serviceError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
		writer := csv.NewWriter(w)
		if writer.Write(csvHeader) != nil {
			return
		}
		for _, row := range rows {
			if writer.Write([]string{row.Amount.String(), spreadsheetText(row.Category), spreadsheetText(row.Description), row.Date}) != nil {
				return
			}
		}
		writer.Flush()
	}
}

func spreadsheetText(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func importCSV(s domain.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "text/csv" {
			fail(w, http.StatusUnsupportedMediaType, "expected Content-Type text/csv")
			return
		}
		reader := csv.NewReader(http.MaxBytesReader(w, r.Body, 1<<20))
		reader.FieldsPerRecord = -1
		header, err := reader.Read()
		if err != nil || len(header) != len(csvHeader) {
			fail(w, http.StatusBadRequest, "expected CSV header: amount,category,description,date")
			return
		}
		header[0] = strings.TrimPrefix(header[0], "\uFEFF")
		if !slices.Equal(header, csvHeader) {
			fail(w, http.StatusBadRequest, "expected CSV header: amount,category,description,date")
			return
		}

		out := domain.BulkResult{Errors: []domain.ImportError{}}
		var transactions []domain.Transaction
		var indexes []int
		for i := 0; ; i++ {
			if err := r.Context().Err(); err != nil {
				serviceError(w, err)
				return
			}
			row, err := reader.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			var tooLarge *http.MaxBytesError
			if i >= domain.MaxImportRows || errors.As(err, &tooLarge) {
				fail(w, http.StatusRequestEntityTooLarge, "CSV exceeds 1000 rows or 1 MiB")
				return
			}
			if err != nil || len(row) != len(csvHeader) {
				out.Errors = append(out.Errors, domain.ImportError{Index: i, Error: "invalid CSV record"})
				continue
			}
			amount, err := domain.ParseMoney(strings.TrimSpace(row[0]))
			if err != nil {
				out.Errors = append(out.Errors, domain.ImportError{Index: i, Error: err.Error()})
				continue
			}
			indexes = append(indexes, i)
			transactions = append(transactions, domain.Transaction{Amount: amount, Category: row[1], Description: row[2], Date: strings.TrimSpace(row[3])})
		}
		out.Rejected = len(out.Errors)
		parsed, err := s.ImportTransactions(r.Context(), transactions, 4)
		out.Accepted, out.Rejected = parsed.Accepted, out.Rejected+parsed.Rejected
		for _, invalid := range parsed.Errors {
			out.Errors = append(out.Errors, domain.ImportError{Index: indexes[invalid.Index], Error: invalid.Error})
		}
		sort.Slice(out.Errors, func(i, j int) bool { return out.Errors[i].Index < out.Errors[j].Index })
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			send(w, http.StatusGatewayTimeout, map[string]any{"error": "request timed out", "result": out})
			return
		}
		if err != nil {
			serviceError(w, err)
			return
		}
		send(w, http.StatusOK, out)
	}
}
