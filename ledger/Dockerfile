FROM golang:1.26-alpine AS builder
WORKDIR /src/ledger
COPY ledger/go.mod ledger/go.sum ./
RUN go mod download
COPY ledger/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger ./cmd/ledger

FROM golang:1.26-alpine AS goose
RUN CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.24.3

FROM alpine:3.23 AS migrations
COPY --from=goose /out/goose /usr/local/bin/goose
COPY ledger/migrations/ /migrations/
USER 65534:65534
ENTRYPOINT ["goose", "-dir", "/migrations"]

FROM alpine:3.23 AS runtime
WORKDIR /app
COPY --from=builder /out/ledger /usr/local/bin/ledger
COPY ledger/budgets.json ./budgets.json
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/ledger"]
