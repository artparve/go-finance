package main

import (
	"github.com/artparve/go-finance/gateway/internal/api"
	"github.com/artparve/go-finance/ledger"
	"log"
	"net/http"
	"time"
)

func main() {
	mux := api.New(ledger.New())
	srv := http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
