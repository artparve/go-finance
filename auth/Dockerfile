FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY auth/go.mod auth/go.sum ./
RUN go mod download
COPY auth/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth ./cmd/auth

FROM alpine:3.23
COPY --from=builder /out/auth /usr/local/bin/auth
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/auth"]
