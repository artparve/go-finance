package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/artparve/go-finance/gateway/internal/api"
	"github.com/artparve/go-finance/ledger"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	service, closeLedger, err := ledger.Open(ctx)
	if err != nil {
		return err
	}
	defer closeLedger()
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	timeout, err := requestTimeout()
	if err != nil {
		return err
	}
	srv := http.Server{Addr: addr, Handler: api.WithTimeout(service, timeout), ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func requestTimeout() (time.Duration, error) {
	raw := os.Getenv("HTTP_REQUEST_TIMEOUT")
	if raw == "" {
		return 2 * time.Second, nil
	}
	timeout, err := time.ParseDuration(raw)
	if err != nil || timeout <= 0 {
		return 0, errors.New("HTTP_REQUEST_TIMEOUT must be a positive Go duration")
	}
	return timeout, nil
}
