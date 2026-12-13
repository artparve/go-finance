FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY ledger/go.mod ledger/go.sum ledger/
COPY gateway/go.mod gateway/go.sum gateway/
RUN go -C gateway mod download
COPY ledger/ ledger/
COPY gateway/ gateway/
RUN CGO_ENABLED=0 go -C gateway build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.23
COPY --from=builder /out/gateway /usr/local/bin/gateway
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]
