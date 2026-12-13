package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

type Postgres struct {
	db    *sql.DB
	cache *redis.Client
}

func Open(ctx context.Context) (*Postgres, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		local := url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(env("DB_USER", "postgres"), env("DB_PASS", "postgres")),
			Host:     net.JoinHostPort(env("DB_HOST", "localhost"), env("DB_PORT", "5432")),
			Path:     env("DB_NAME", "cashcraft"),
			RawQuery: "sslmode=disable",
		}
		dsn = local.String()
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("PostgreSQL connection failed")
	}
	slog.Info("PostgreSQL connected")
	index, err := strconv.Atoi(env("REDIS_DB", "0"))
	if err != nil || index < 0 {
		db.Close()
		return nil, errors.New("REDIS_DB must be a nonnegative integer")
	}
	cache := redis.NewClient(&redis.Options{
		Addr:                  env("REDIS_ADDR", "localhost:6379"),
		Password:              os.Getenv("REDIS_PASSWORD"),
		DB:                    index,
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
		DialTimeout:           250 * time.Millisecond,
		ReadTimeout:           250 * time.Millisecond,
		WriteTimeout:          250 * time.Millisecond,
	})
	if err := cache.Ping(ctx).Err(); err != nil {
		slog.Warn("Redis unavailable at startup")
	} else {
		slog.Info("Redis connected")
	}
	return &Postgres{db: db, cache: cache}, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (p *Postgres) Close() error {
	return errors.Join(p.cache.Close(), p.db.Close())
}

func lockCategory(ctx context.Context, tx *sql.Tx, owner, category string) error {
	// Serialize budget updates and spending in the same account/category.
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array($1::text, $2::text)::text, 0))`, owner, category)
	return err
}

func touchReportRevision(ctx context.Context, tx *sql.Tx, owner string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO ledger_revisions(owner_id, revision) VALUES($1, 1)
		ON CONFLICT (owner_id) DO UPDATE SET revision = ledger_revisions.revision + 1`, owner)
	return err
}

func (p *Postgres) SetBudget(ctx context.Context, budget Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}
	owner := Account(ctx)
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockCategory(ctx, tx, owner, budget.Category); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO budgets(owner_id, category, limit_amount) VALUES($1, $2, $3::bigint / 100.00)
		ON CONFLICT (owner_id, category) DO UPDATE SET limit_amount = excluded.limit_amount`, owner, budget.Category, budget.Limit)
	if err != nil {
		return err
	}
	if err := touchReportRevision(ctx, tx, owner); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *Postgres) ListBudgets(ctx context.Context) ([]Budget, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT category, (limit_amount * 100)::bigint FROM budgets WHERE owner_id = $1 ORDER BY category`, Account(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	budgets := []Budget{}
	for rows.Next() {
		var budget Budget
		if err := rows.Scan(&budget.Category, &budget.Limit); err != nil {
			return nil, err
		}
		budgets = append(budgets, budget)
	}
	return budgets, rows.Err()
}

func (p *Postgres) AddTransaction(ctx context.Context, expense Transaction) (Transaction, error) {
	if err := expense.Validate(); err != nil {
		return Transaction{}, err
	}
	owner := Account(ctx)
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return Transaction{}, err
	}
	defer tx.Rollback()
	if err := lockCategory(ctx, tx, owner, expense.Category); err != nil {
		return Transaction{}, err
	}
	var withinLimit bool
	err = tx.QueryRowContext(ctx, `SELECT COALESCE((
		SELECT limit_amount >= $3::bigint / 100.00 + (SELECT COALESCE(SUM(amount), 0)
			FROM expenses WHERE owner_id = $1 AND category = $2)
		FROM budgets WHERE owner_id = $1 AND category = $2
	), true)`, owner, expense.Category, expense.Amount).Scan(&withinLimit)
	if err != nil {
		return Transaction{}, err
	}
	if !withinLimit {
		return Transaction{}, ErrBudgetExceeded
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO expenses(owner_id, amount, category, description, date)
		VALUES($1, $2::bigint / 100.00, $3, $4, $5::text::date) RETURNING id`,
		owner, expense.Amount, expense.Category, expense.Description, expense.Date).Scan(&expense.ID)
	if err != nil {
		return Transaction{}, err
	}
	if err := touchReportRevision(ctx, tx, owner); err != nil {
		return Transaction{}, err
	}
	return expense, tx.Commit()
}

func (p *Postgres) ListTransactions(ctx context.Context) ([]Transaction, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT id, (amount * 100)::bigint, category, description, date
		FROM expenses WHERE owner_id = $1 ORDER BY date DESC, id DESC`, Account(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	expenses := []Transaction{}
	for rows.Next() {
		var expense Transaction
		var date time.Time
		if err := rows.Scan(&expense.ID, &expense.Amount, &expense.Category, &expense.Description, &date); err != nil {
			return nil, err
		}
		expense.Date = date.Format(time.DateOnly)
		expenses = append(expenses, expense)
	}
	return expenses, rows.Err()
}

func (p *Postgres) GetReportSummary(ctx context.Context, from, to string) (map[string]Money, error) {
	owner := Account(ctx)
	var revision int64
	if err := p.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT revision FROM ledger_revisions WHERE owner_id = $1), 0)`, owner).Scan(&revision); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("report:summary:%q:%d:%s:%s", owner, revision, from, to)
	if value, err := p.cache.Get(ctx, key).Bytes(); err == nil {
		var cached map[string]Money
		if json.Unmarshal(value, &cached) == nil && cached != nil {
			slog.Info("report cache hit")
			return cached, nil
		}
	}
	slog.Info("report cache miss")
	rows, err := p.db.QueryContext(ctx, `SELECT category, (SUM(amount) * 100)::bigint FROM expenses
		WHERE owner_id = $1 AND date BETWEEN $2::text::date AND $3::text::date GROUP BY category`, owner, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	totals := make(map[string]Money)
	for rows.Next() {
		var category string
		var total Money
		if err := rows.Scan(&category, &total); err != nil {
			return nil, err
		}
		totals[category] = total
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if data, err := json.Marshal(totals); err == nil {
		_ = p.cache.Set(ctx, key, data, 30*time.Second).Err()
	}
	return totals, nil
}
