.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

PROTOC ?= protoc
COMPOSE ?= docker compose

build:
	go -C ledger build ./...
	go -C gateway build ./...

test:
	go -C intro test -race ./...
	go -C ledger test -race ./...
	go -C gateway test -race ./...

migrate-up:
	$(COMPOSE) run --build --rm migrate up

migrate-down:
	$(COMPOSE) run --build --rm migrate down

compose-up:
	$(COMPOSE) up -d --build --wait

compose-down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f gateway ledger db

proto:
	$(PROTOC) -I proto --go_out=ledger --go_opt=paths=source_relative --go-grpc_out=ledger --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
	$(PROTOC) -I proto --go_out=gateway --go_opt=paths=source_relative --go-grpc_out=gateway --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
