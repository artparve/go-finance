package api

import (
	"errors"
	"math"
	"net/http"
	"sort"

	"github.com/artparve/go-finance/ledger/domain"
)

type reportResponse struct {
	From       string           `json:"from"`
	To         string           `json:"to"`
	Total      domain.Money     `json:"total"`
	Categories []reportCategory `json:"categories"`
}

type reportCategory struct {
	Category    string        `json:"category"`
	Spent       domain.Money  `json:"spent"`
	Budget      *domain.Money `json:"budget"`
	BudgetUsage *float64      `json:"budget_used_percent"`
}

func reportSummary(s domain.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		period, err := domain.ParsePeriod(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		if err != nil {
			serviceError(w, err)
			return
		}
		totals, err := s.GetReportSummary(r.Context(), period.From, period.To)
		if err != nil {
			serviceError(w, err)
			return
		}
		budgets, err := s.ListBudgets(r.Context())
		if err != nil {
			serviceError(w, err)
			return
		}

		categories := make(map[string]reportCategory, len(totals)+len(budgets))
		report := reportResponse{From: period.From, To: period.To, Categories: []reportCategory{}}
		for name, spent := range totals {
			if spent > math.MaxInt64-report.Total {
				serviceError(w, errors.New("report total exceeds supported range"))
				return
			}
			report.Total += spent
			categories[name] = reportCategory{Category: name, Spent: spent}
		}
		for _, budget := range budgets {
			entry := categories[budget.Category]
			entry.Category = budget.Category
			limit := budget.Limit
			used := math.Round(float64(entry.Spent)/float64(limit)*10000) / 100
			entry.Budget, entry.BudgetUsage = &limit, &used
			categories[entry.Category] = entry
		}
		for _, category := range categories {
			report.Categories = append(report.Categories, category)
		}
		sort.Slice(report.Categories, func(i, j int) bool { return report.Categories[i].Category < report.Categories[j].Category })
		send(w, http.StatusOK, report)
	}
}
