# Go Finance

Go Finance учитывает личные траты и бюджеты по категориям, строит отчёты за выбранный период и принимает данные из CSV или Google Таблиц.

[Действующий API](https://185-182-108-216.sslip.io/ping) · [OpenAPI](openapi.yaml) · [Google Таблицы](google-sheets/README.md)

## Запуск тестового стенда

Понадобятся Docker с Compose и, для запуска тестов вне Docker, Go 1.23 или новее. Тестовый Gateway доступен только на компьютере, где запущен Compose.

```sh
cp .env.example .env
make compose-up
curl -fsS http://127.0.0.1:8080/ping
bash deploy/smoke.sh
```

Compose запускает PostgreSQL и Redis, применяет миграции Goose, затем запускает Auth, Ledger и Gateway. Для применения миграций отдельно поднимите `docker compose up -d --wait db` и запустите `make migrate-up`. `make migrate-down` откатывает последнюю миграцию. `make logs` показывает журналы, `make compose-down` останавливает сервисы, сохраняя данные PostgreSQL. `make build` собирает бинарники в `bin/`, `make test` запускает тесты с детектором гонок.

### Конфигурация

| Переменная | Назначение |
|---|---|
| `DB_PASSWORD` | Пароль PostgreSQL для Compose; примеры в `.env.example` предназначены для локальной проверки |
| `DATABASE_URL` | DSN для Ledger, Auth и миграций; в Compose сформирован по умолчанию |
| `JWT_SECRET` | Общий ключ JWT у Gateway и Auth, минимум 32 байта |
| `HTTP_PORT` | Порт Gateway на хосте, по умолчанию `8080` |
| `HTTP_REQUEST_TIMEOUT` | Таймаут HTTP-запроса, по умолчанию `2s` |
| `LEDGER_ADDR`, `AUTH_ADDR` | Адреса gRPC для Gateway, в Compose `ledger:50051` и `auth:50052` |
| `LEDGER_LISTEN`, `AUTH_LISTEN` | Адреса слушателей gRPC, по умолчанию `0.0.0.0:50051` и `0.0.0.0:50052` |
| `REDIS_ADDR`, `REDIS_DB`, `REDIS_PASSWORD` | Настройки Redis для Ledger |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME` | Параметры подключения Ledger вне Compose, когда `DATABASE_URL` не задан |

## Сценарий API

Для первого входа задайте `FINANCE_DEMO_EMAIL` и `FINANCE_DEMO_PASSWORD` в терминале. В примере пароль передаётся через JSON, а токен остаётся в переменной текущего сеанса.

```sh
api=https://185-182-108-216.sslip.io/api
credentials=$(jq -nc --arg email "$FINANCE_DEMO_EMAIL" --arg password "$FINANCE_DEMO_PASSWORD" \
  '{email:$email,password:$password}')
token=$(curl -fsS "$api/auth/register" -H 'Content-Type: application/json' \
  -d "$credentials" | jq -er .token)
# Для существующего аккаунта используйте /auth/login вместо /auth/register.

curl -fsS "$api/budgets" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"category":"Продукты","limit":2000}'
curl -fsS "$api/transactions" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"category":"Продукты","amount":420.50,"description":"Чек 1","date":"2026-12-12"}'
curl -fsS "$api/reports/summary?from=2026-12-01&to=2026-12-31" \
  -H "Authorization: Bearer $token"
```

Для нового аккаунта итог — 420,50 ₽, доля использования бюджета — 21,03%. Лимит относится ко всем тратам категории, а отчёт включает только операции выбранного периода. При превышении лимита API возвращает `409` и не создаёт запись. Заголовок `Authorization: Bearer …` обязателен для операций с данными.

Для импорта используйте UTF-8 CSV с заголовком `amount,category,description,date`, до 1000 строк и 1 МиБ.

```sh
curl -fsS "$api/transactions/import.csv" -H "Authorization: Bearer $token" \
  -H 'Content-Type: text/csv' --data-binary @transactions.csv
curl -fsS "$api/transactions/export.csv" -H "Authorization: Bearer $token" \
  -o transactions-export.csv
```

Импорт возвращает число принятых и отклонённых строк и список ошибок с индексами от нуля. `POST /api/transactions/bulk?workers=4` принимает те же транзакции в виде JSON-массива. При таймауте возвращается `504` с частичной сводкой импорта. Повторный запуск всего пакета может повторно сохранить принятые ранее строки.

## Устройство

- `gateway` предоставляет HTTP API. Он проверяет JWT и обращается к Auth и Ledger по gRPC.
- `auth` регистрирует пользователей, хранит хеши паролей в PostgreSQL и выдаёт токены на один час.
- `ledger` содержит модели, сервис и адаптеры PostgreSQL и Redis. Расходы хранятся с точностью до копейки. Проверка лимита и запись выполняются в одной транзакции с блокировкой категории конкретного аккаунта. Кеш отчёта действует 30 секунд и обновляется при изменении данных.
- `proto` содержит gRPC-контракты. Для генерации установите `protoc`, `protoc-gen-go@v1.36.8` и `protoc-gen-go-grpc@v1.5.1`, добавьте их в `PATH` и выполните `make proto`.
- `google-sheets` содержит Apps Script, форму подключения и сценарий демонстрации.

## Развёртывание

Пуш в `main` запускает [Deploy Go Finance](.github/workflows/deploy.yml). GitHub Actions проверяет четыре Go-модуля, PostgreSQL и Redis, поднимает тестовый Compose и проходит HTTP-сценарий. Затем workflow собирает образы, передаёт их на сервер, запускает соответствующий коммит через Docker Compose в окружении `prod` и проверяет публичный `/ping` по HTTPS.

Окружение GitHub использует переменные `DEPLOY_HOST`, `DEPLOY_PORT` и `DEPLOY_DOMAIN`, а также секрет `DEPLOY_SSH_KEY`. Постоянные тома остаются на сервере. Пароль PostgreSQL и ключ JWT создаются при первом развёртывании. Caddy получает и обновляет сертификат для домена API.

## Ветки курса

[ДЗ 7](https://github.com/artparve/go-finance/tree/hw/07) · [ДЗ 8](https://github.com/artparve/go-finance/tree/hw/08) · [ДЗ 9](https://github.com/artparve/go-finance/tree/hw/09) · [ДЗ 10](https://github.com/artparve/go-finance/tree/hw/10) · [ДЗ 11](https://github.com/artparve/go-finance/tree/hw/11) · [ДЗ 12](https://github.com/artparve/go-finance/tree/hw/12)
