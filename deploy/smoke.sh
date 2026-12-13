#!/usr/bin/env bash
set -euo pipefail
base=${1:-http://127.0.0.1:8080}
api=$base/api

curl -fsS "$base/ping" | grep -Fxq pong
curl -fsS "$api/budgets" -H 'Content-Type: application/json' \
    -d '{"category":"smoke","limit":200}' | jq -e '.limit == 200'
curl -fsS "$api/transactions" -H 'Content-Type: application/json' \
    -d '{"category":"smoke","amount":42.50,"date":"2026-01-02"}' | jq -e '.amount == 42.50'
curl -fsS "$api/transactions" | jq -e 'any(.[]; .category == "smoke")'
curl -fsS "$api/reports/summary?from=2026-01-01&to=2026-01-31" | jq -e '.smoke == 42.50'
curl -fsS "$api/transactions/bulk?workers=2" -H 'Content-Type: application/json' \
    -d '[{"category":"smoke","amount":1,"date":"2026-01-03"},{"category":"smoke","amount":300,"date":"2026-01-03"}]' \
    | jq -e '.accepted == 1 and .rejected == 1'
