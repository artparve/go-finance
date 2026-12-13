.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

PROTOC ?= protoc
COMPOSE ?= docker compose

build:
	mkdir -p bin
	go -C ledger build -o ../bin/ledger ./cmd/ledger
	go -C gateway build -o ../bin/gateway ./cmd/gateway
	go -C auth build -o ../bin/auth ./cmd/auth

test:
	go -C intro test -race ./...
	go -C ledger test -race ./...
	go -C gateway test -race ./...
	go -C auth test -race ./...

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
	$(PROTOC) -I proto --go_out=auth --go_opt=paths=source_relative --go-grpc_out=auth --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
	$(PROTOC) -I proto --go_out=gateway --go_opt=paths=source_relative --go-grpc_out=gateway --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
