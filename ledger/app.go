package ledger

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/artparve/go-finance/ledger/internal/repository/budgetcache"
	"github.com/artparve/go-finance/ledger/internal/repository/postgres"
	"github.com/artparve/go-finance/ledger/internal/repository/reportcache"
	"github.com/artparve/go-finance/ledger/internal/service"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

// Open assembles Ledger and returns a function that closes its resources.
func Open(ctx context.Context) (Service, func() error, error) {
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
		return nil, nil, errors.New("invalid PostgreSQL configuration")
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, nil, errors.New("PostgreSQL connection failed")
	}
	slog.Info("PostgreSQL connected")
	index, err := strconv.Atoi(env("REDIS_DB", "0"))
	if err != nil || index < 0 {
		db.Close()
		return nil, nil, errors.New("REDIS_DB must be a nonnegative integer")
	}
	cache := redis.NewClient(redisOptions(env("REDIS_ADDR", "localhost:6379"), os.Getenv("REDIS_PASSWORD"), index))
	if err := cache.Ping(ctx).Err(); err != nil {
		slog.Warn("Redis unavailable at startup")
	} else {
		slog.Info("Redis connected")
	}
	closeResources := func() error {
		return errors.Join(cache.Close(), db.Close())
	}
	return service.New(postgres.New(db), reportcache.New(cache), budgetcache.New(cache)), closeResources, nil
}

func redisOptions(addr, password string, db int) *redis.Options {
	const timeout = 250 * time.Millisecond
	return &redis.Options{
		Addr:                  addr,
		Password:              password,
		DB:                    db,
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
		DialTimeout:           timeout,
		ReadTimeout:           timeout,
		WriteTimeout:          timeout,
		PoolTimeout:           timeout,
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
