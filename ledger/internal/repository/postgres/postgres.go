package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
)

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Repository struct {
	db *sql.DB
	q  executor
}

func New(db *sql.DB) *Repository {
	return &Repository{db: db, q: db}
}

func (p *Repository) WithinCategory(ctx context.Context, category string, fn func(domain.CategoryRepository) error) error {
	owner := domain.Account(ctx)
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array($1::text, $2::text)::text, 0))`, owner, category)
	if err != nil {
		return err
	}
	if err := fn(&Repository{q: tx}); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ledger_revisions(owner_id, revision) VALUES($1, 1)
		ON CONFLICT (owner_id) DO UPDATE SET revision = ledger_revisions.revision + 1`, owner)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Repository) Budget(ctx context.Context, category string) (domain.Budget, bool, error) {
	budget := domain.Budget{Category: category}
	err := p.q.QueryRowContext(ctx, `SELECT (limit_amount * 100)::bigint FROM budgets WHERE owner_id = $1 AND category = $2`,
		domain.Account(ctx), category).Scan(&budget.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, false, nil
	}
	return budget, err == nil, err
}

func (p *Repository) UpsertBudget(ctx context.Context, budget domain.Budget) error {
	_, err := p.q.ExecContext(ctx, `INSERT INTO budgets(owner_id, category, limit_amount) VALUES($1, $2, $3::bigint / 100.00)
		ON CONFLICT (owner_id, category) DO UPDATE SET limit_amount = excluded.limit_amount`, domain.Account(ctx), budget.Category, budget.Limit)
	return err
}

func (p *Repository) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := p.q.QueryContext(ctx, `SELECT category, (limit_amount * 100)::bigint FROM budgets WHERE owner_id = $1 ORDER BY category`, domain.Account(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	budgets := []domain.Budget{}
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.Category, &budget.Limit); err != nil {
			return nil, err
		}
		budgets = append(budgets, budget)
	}
	return budgets, rows.Err()
}

func (p *Repository) Spent(ctx context.Context, category string) (domain.Money, error) {
	var amount domain.Money
	err := p.q.QueryRowContext(ctx, `SELECT (COALESCE(SUM(amount), 0) * 100)::bigint
		FROM expenses WHERE owner_id = $1 AND category = $2`, domain.Account(ctx), category).Scan(&amount)
	return amount, err
}

func (p *Repository) InsertExpense(ctx context.Context, expense domain.Transaction) (domain.Transaction, error) {
	err := p.q.QueryRowContext(ctx, `INSERT INTO expenses(owner_id, amount, category, description, date)
		VALUES($1, $2::bigint / 100.00, $3, $4, $5::text::date) RETURNING id`,
		domain.Account(ctx), expense.Amount, expense.Category, expense.Description, expense.Date).Scan(&expense.ID)
	return expense, err
}

func (p *Repository) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := p.q.QueryContext(ctx, `SELECT id, (amount * 100)::bigint, category, description, date
		FROM expenses WHERE owner_id = $1 ORDER BY date DESC, id DESC`, domain.Account(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	expenses := []domain.Transaction{}
	for rows.Next() {
		var expense domain.Transaction
		var date time.Time
		if err := rows.Scan(&expense.ID, &expense.Amount, &expense.Category, &expense.Description, &date); err != nil {
			return nil, err
		}
		expense.Date = date.Format(time.DateOnly)
		expenses = append(expenses, expense)
	}
	return expenses, rows.Err()
}

func (p *Repository) Revision(ctx context.Context) (int64, error) {
	var revision int64
	err := p.q.QueryRowContext(ctx, `SELECT COALESCE((SELECT revision FROM ledger_revisions WHERE owner_id = $1), 0)`,
		domain.Account(ctx)).Scan(&revision)
	return revision, err
}

func (p *Repository) Categories(ctx context.Context, period domain.Period) ([]string, error) {
	rows, err := p.q.QueryContext(ctx, `SELECT DISTINCT category FROM expenses
		WHERE owner_id = $1 AND date BETWEEN $2::text::date AND $3::text::date`, domain.Account(ctx), period.From, period.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (p *Repository) CategoryTotal(ctx context.Context, period domain.Period, category string) (domain.Money, error) {
	var amount domain.Money
	err := p.q.QueryRowContext(ctx, `SELECT (COALESCE(SUM(amount), 0) * 100)::bigint FROM expenses
		WHERE owner_id = $1 AND category = $2 AND date BETWEEN $3::text::date AND $4::text::date`,
		domain.Account(ctx), category, period.From, period.To).Scan(&amount)
	return amount, err
}
