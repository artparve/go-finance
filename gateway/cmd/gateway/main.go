package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/artparve/go-finance/gateway/internal/api"
	"github.com/artparve/go-finance/gateway/internal/grpcauth"
	"github.com/artparve/go-finance/gateway/internal/grpcledger"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ledgerAddr := os.Getenv("LEDGER_ADDR")
	if ledgerAddr == "" {
		ledgerAddr = "localhost:50051"
	}
	service, err := grpcledger.Open(ledgerAddr)
	if err != nil {
		return err
	}
	defer service.Close()
	log.Printf("Gateway configured for Ledger at %s", ledgerAddr)
	authAddr := os.Getenv("AUTH_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50052"
	}
	auth, closeAuth, err := grpcauth.Open(authAddr)
	if err != nil {
		return err
	}
	defer closeAuth()
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) < 32 {
		return errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	timeout, err := requestTimeout()
	if err != nil {
		return err
	}
	srv := http.Server{Addr: addr, Handler: api.Secured(service, auth, key, timeout), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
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
