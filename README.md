# Go Finance

Учебное приложение по Go для учёта расходов. Можно задать бюджет по категории, загрузить расходы из CSV и получить отчёт в Google Таблицах.

[API /ping](https://185-182-108-216.sslip.io/ping), [OpenAPI](openapi.yaml), [Google Таблицы](google-sheets/README.md).

## Локальный запуск

Понадобятся Docker с Compose и Bash. Для тестов вне Docker нужен Go 1.23+.

```sh
test -f .env || cp .env.example .env
make compose-up
curl -fsS http://127.0.0.1:8080/ping
bash deploy/smoke.sh
```

`/ping` возвращает `pong`. Compose поднимает PostgreSQL и Redis, запускает миграции Goose, затем Auth, Ledger и Gateway. Gateway слушает на `127.0.0.1:8080`.

- `make test` запускает тесты с детектором гонок, `make build` собирает бинарники в `bin/`.
- `make logs` показывает логи. `make compose-down` останавливает стенд и сохраняет том базы.
- Чтобы применить миграции отдельно, выполни `docker compose up -d --wait db` и `make migrate-up`. `make migrate-down` откатывает последнюю миграцию.

### Настройки

| Переменные | Где используются |
|---|---|
| `DB_PASSWORD`, `DATABASE_URL` | Пароль PostgreSQL и адрес для Ledger, Auth и Goose. В Compose адрес собирается из `DB_PASSWORD`. |
| `JWT_SECRET` | Общий ключ JWT у Gateway и Auth, минимум 32 байта. |
| `HTTP_PORT`, `HTTP_REQUEST_TIMEOUT` | Порт на хосте и таймаут HTTP. По умолчанию `8080` и `2s`. |
| `LEDGER_ADDR`, `AUTH_ADDR` | Адреса gRPC для Gateway, в Compose это `ledger:50051` и `auth:50052`. |
| `LEDGER_LISTEN`, `AUTH_LISTEN` | Адреса слушателей gRPC, по умолчанию `0.0.0.0:50051` и `0.0.0.0:50052`. |
| `LEDGER_METRICS_LISTEN` | HTTP-адрес метрик Ledger, по умолчанию `127.0.0.1:9090`. |
| `REDIS_ADDR`, `REDIS_DB`, `REDIS_PASSWORD` | Подключение Ledger к Redis. |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME` | Подключение Ledger вне Compose, если `DATABASE_URL` не задан. |

Значения в `.env.example` подходят для локальной проверки.

### Метрики кеша Ledger

`GET /metrics` возвращает JSON со счётчиками `report` и `budget` за время работы процесса. В Compose запрос можно выполнить внутри контейнера Ledger.

```sh
docker compose exec ledger wget -qO- http://127.0.0.1:9090/metrics
```

`hits` считает выданные записи кеша. `misses` считает отсутствующие, нечитаемые или устаревшие записи. `get_errors` считает ошибки чтения из Redis, включая таймауты. `set_errors` считает сбои заполнения кеша. У бюджетов есть также `delete_errors` для сбоев удаления после записи. При ошибке чтения Ledger использует PostgreSQL и пропускает заполнение кеша для этого чтения.

Тест поведения отчёта при отказе и зависании Redis запускается без внешних сервисов.

```sh
go -C ledger test -race -v -run TestReportWithRedisFailure ./...
```

## Проверка API

Задай `FINANCE_DEMO_EMAIL` и `FINANCE_DEMO_PASSWORD` для тестового аккаунта. При повторном входе используй `/auth/login` вместо `/auth/register`.

```sh
api=http://127.0.0.1:8080/api
credentials=$(jq -nc --arg email "$FINANCE_DEMO_EMAIL" --arg password "$FINANCE_DEMO_PASSWORD" \
  '{email:$email,password:$password}')
token=$(curl -fsS "$api/auth/register" -H 'Content-Type: application/json' \
  -d "$credentials" | jq -er .token)

curl -fsS "$api/budgets" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"category":"Продукты","limit":2000}'
curl -fsS "$api/transactions" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"category":"Продукты","amount":420.50,"description":"Чек 1","date":"2026-12-12"}'
curl -fsS "$api/reports/summary?from=2026-12-01&to=2026-12-31" \
  -H "Authorization: Bearer $token"
```

Ожидается 420,50 ₽ в отчёте и 21,03% от лимита. Лимит действует на все траты категории. В отчёт входят траты за указанные даты. Расход сверх лимита возвращает `409` и не записывается.

### CSV и пакетный импорт

CSV в UTF-8 с заголовком `amount,category,description,date`. Лимит файла — 1000 строк и 1 МиБ.

```sh
curl -fsS "$api/transactions/import.csv" -H "Authorization: Bearer $token" \
  -H 'Content-Type: text/csv' --data-binary @transactions.csv
curl -fsS "$api/transactions/export.csv" -H "Authorization: Bearer $token" \
  -o transactions-export.csv
```

`POST /api/transactions/bulk?workers=4` принимает массив транзакций в JSON. Оба импорта возвращают число принятых и отклонённых строк и ошибки с индексами от нуля. По таймауту API возвращает `504` и частичный результат. При повторной отправке всего пакета уже принятые строки могут сохраниться ещё раз.

## Структура

- `gateway` принимает HTTP, проверяет JWT и вызывает Auth и Ledger по gRPC.
- `auth` хранит хеши паролей в PostgreSQL и выдаёт JWT на час.
- `ledger` хранит бюджеты и траты в PostgreSQL. Проверка лимита и запись идут в одной транзакции. Отчёт кешируется в Redis на 30 секунд. После записи следующий запрос пересчитает отчёт.
- `proto` содержит gRPC-контракты. Чтобы обновить Go-файлы, установи `protoc`, `protoc-gen-go@v1.36.8` и `protoc-gen-go-grpc@v1.5.1` и выполни `make proto`.
- `google-sheets` содержит Apps Script и форму входа.

## Деплой

При пуше в `main` запускается [Deploy Go Finance](.github/workflows/deploy.yml). GitHub Actions прогоняет тесты и проверяет Compose, собирает образы, отправляет их на сервер, запускает Compose и проверяет `/ping` по HTTPS.

В окружении `prod` используются `DEPLOY_HOST`, `DEPLOY_PORT`, `DEPLOY_DOMAIN` и секрет `DEPLOY_SSH_KEY`. Пароль базы и ключ JWT создаются на сервере при первом запуске. Caddy получает сертификат для домена API.

## Ветки курса

[ДЗ 7](https://github.com/artparve/go-finance/tree/hw/07), [ДЗ 8](https://github.com/artparve/go-finance/tree/hw/08), [ДЗ 9](https://github.com/artparve/go-finance/tree/hw/09), [ДЗ 10](https://github.com/artparve/go-finance/tree/hw/10), [ДЗ 11](https://github.com/artparve/go-finance/tree/hw/11), [ДЗ 12](https://github.com/artparve/go-finance/tree/hw/12).
