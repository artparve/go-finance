#!/usr/bin/env bash
set -euo pipefail
trap 'printf "Smoke check failed on line %d\n" "$LINENO" >&2' ERR

base=${1:-http://127.0.0.1:8080}
api=$base/api
tag=$(openssl rand -hex 8)
password=$(openssl rand -hex 16)

register() {
    curl -fsS "$api/auth/register" -H 'Content-Type: application/json' \
        -d "$(jq -nc --arg email "$1" --arg password "$password" '{email:$email,password:$password}')"
}

request() {
    curl -fsS -H "Authorization: Bearer $token" "$@"
}

curl -fsS "$base/ping" | grep -Fxq pong
test "$(curl -sS -o /dev/null -w '%{http_code}' "$api/transactions")" = 401
register "smoke-$tag@example.test" | jq -e '.token_type == "Bearer"'
token=$(curl -fsS "$api/auth/login" -H 'Content-Type: application/json' \
    -d "$(jq -nc --arg email "smoke-$tag@example.test" --arg password "$password" '{email:$email,password:$password}')" \
    | jq -er .token)

request "$api/budgets" -H 'Content-Type: application/json' -d '{"category":"smoke","limit":200}' | jq -e '.limit == 200'
request "$api/transactions" -H 'Content-Type: application/json' \
    -d '{"category":"smoke","amount":42.50,"date":"2026-01-02"}' | jq -e '.amount == 42.50'
request "$api/transactions" | jq -e 'any(.[]; .category == "smoke")'
request "$api/reports/summary?from=2026-01-01&to=2026-01-31" \
    | jq -e '.total == 42.50 and .categories[0].budget_used_percent == 21.25'

request "$api/transactions/bulk?workers=2" -H 'Content-Type: application/json' \
    -d '[{"category":"smoke","amount":1,"date":"2026-01-03"},{"category":"smoke","amount":300,"date":"2026-01-03"}]' \
    | jq -e '.accepted == 1 and .rejected == 1 and .errors[0].index == 1'

printf '%s\n' 'amount,category,description,date' '7.25,smoke,CSV,2026-01-05' 'bad,smoke,CSV,2026-01-05' \
    | request "$api/transactions/import.csv" -H 'Content-Type: text/csv' --data-binary @- \
    | jq -e '.accepted == 1 and .rejected == 1 and .errors[0].index == 1'
request "$api/transactions/export.csv" | grep -q '^7\.25,smoke,CSV,2026-01-05$'
request "$api/reports/summary?from=2026-01-01&to=2026-01-31" | jq -e '.total == 50.75'

token=$(register "other-$tag@example.test" | jq -er .token)
request "$api/transactions" | jq -e 'length == 0'
request "$api/budgets" | jq -e 'length == 0'
request "$api/reports/summary?from=2026-01-01&to=2026-01-31" | jq -e '.total == 0'
