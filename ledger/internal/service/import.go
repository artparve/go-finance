package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/artparve/go-finance/ledger/domain"
)

type importJob struct {
	index   int
	expense domain.Transaction
}

type importResult struct {
	index int
	err   error
}

func (l *Ledger) ImportTransactions(ctx context.Context, expenses []domain.Transaction, count int) (domain.BulkResult, error) {
	if count < 1 || count > domain.MaxImportWorkers || len(expenses) > domain.MaxImportRows {
		return domain.BulkResult{}, fmt.Errorf("%w: invalid batch size or worker count", domain.ErrInvalidInput)
	}
	jobs := make(chan importJob)
	results := make(chan importResult)
	collected := make(chan domain.BulkResult, 1)
	go collectImport(results, collected)

	var workers sync.WaitGroup
	for range min(count, len(expenses)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				_, err := l.AddTransaction(ctx, job.expense)
				results <- importResult{index: job.index, err: err}
			}
		}()
	}

send:
	for i, expense := range expenses {
		select {
		case jobs <- importJob{index: i, expense: expense}:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	workers.Wait()
	close(results)
	return <-collected, ctx.Err()
}

func collectImport(results <-chan importResult, done chan<- domain.BulkResult) {
	var accepted, rejected atomic.Int64
	failures := []domain.ImportError{}
	for result := range results {
		switch {
		case result.err == nil:
			accepted.Add(1)
		case errors.Is(result.err, context.Canceled), errors.Is(result.err, context.DeadlineExceeded):
			// Canceled rows do not count as processed.
		default:
			rejected.Add(1)
			message := "internal error"
			if errors.Is(result.err, domain.ErrInvalidInput) || errors.Is(result.err, domain.ErrBudgetExceeded) {
				message = result.err.Error()
			} else {
				slog.Error("batch expense failed", "index", result.index, "err", result.err)
			}
			failures = append(failures, domain.ImportError{Index: result.index, Error: message})
		}
	}
	sort.Slice(failures, func(i, j int) bool { return failures[i].Index < failures[j].Index })
	done <- domain.BulkResult{Accepted: int(accepted.Load()), Rejected: int(rejected.Load()), Errors: failures}
}
