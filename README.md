# Go Finance

Учебное приложение для учёта расходов. Требуется Go 1.22+. Команды выполняются из корня проекта.

## 01 · CLI

`go -C intro run . one "two words"` выводит пользователя, аргументы и версию Go.

## 02 · Gateway и Ledger

Запусти демонстрацию в памяти командой `go -C ledger run ./cmd/ledger`. Для HTTP запусти `go -C gateway run ./cmd/gateway`, затем во втором терминале `curl.exe http://127.0.0.1:8080/ping`. Ожидается pong.

## 03 · Бюджеты и JSON

Ledger загружает массив бюджетов через io.Reader. При лимите 1000 операции 450 и 550 проходят, ещё 1 даёт budget exceeded. Без бюджета ограничений нет. SetBudget заменяет лимит по категории.

## 04 · Валидация

CheckValid принимает Transaction и Budget. Демонстрация выводит ошибки двух пустых объектов. При ошибке загрузки весь массив отклоняется.

## 05 · HTTP API

Gateway использует свой экземпляр Ledger в памяти. Достаточно запустить Gateway. Перезапуск сбрасывает состояние. Доступ только локально без авторизации. Суммы задаются целыми рублями. Лимит действует на все расходы категории.

Пример для PowerShell 7. Повторный POST расхода вернёт 409, GET покажет единственную запись.

```powershell
$api = 'http://127.0.0.1:8080/api'
curl.exe -i "$api/budgets" -H 'Content-Type: application/json' -d '{"category":"food","limit":700}'
curl.exe -i "$api/budgets"
curl.exe -i "$api/transactions" -H 'Content-Type: application/json' -d '{"category":"food","amount":450,"description":"lunch","date":"2026-12-12"}'
curl.exe -i "$api/transactions"
```

POST возвращает 201 и объект, GET — 200 и массив. Ошибка формата или полей даёт 400, превышение лимита — 409, внутренняя ошибка — 500. Формат ошибки `{"error":"budget exceeded"}`.

## 06 · Тесты и покрытие

Для изоляции каждый тест получает новый Store. HTTP-подтесты внутри одной цепочки выполняются последовательно. Тест конкурентного списания запускает 50 горутин при лимите 10.

```powershell
foreach ($module in 'ledger','gateway') {
    go -C $module test '-coverprofile=cover.out' ./...
    go -C $module tool cover '-func=cover.out'
    go -C $module vet ./...
}
```

Покрытие операторов с учётом cmd на Go 1.27.4 — Ledger 72,2%, Gateway 88,7%. Для самих пакетов ledger и internal/api — 91,2% и 93,2%. В среде с cgo и C-компилятором дополнительно выполни `go -C ledger test -race ./...`.

## Дальнейшая реализация

- 07–08. Перенести состояние в PostgreSQL, добавить миграции Goose, кеш отчётов Redis и внедрение репозиториев. Для дробных сумм перейти к точным минимальным денежным единицам и NUMERIC(14,2) в БД.
- 09–10. Реализовать отчёты по периоду с отменой и пакетный импорт с ограниченным числом воркеров. Проверку лимита и запись объединить в транзакцию с блокировкой бюджета категории.
- 11–12. Собрать образы и Compose, заменить внутрипроцессный вызов Ledger на gRPC. Сохранить HTTP-тесты как проверку контракта.
- Финал. Добавить Auth и JWT, разделить данные и кеш по пользователям, реализовать CSV, OpenAPI и Google Apps Script. До появления авторизации использовать только тестовые данные локально.

## 07 · PostgreSQL и Redis

Поддерживается Go 1.23 и выше. Gateway открывает соединение с PostgreSQL при запуске. Задайте `DATABASE_URL` в окружении. Для локальной проверки также поддерживаются `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME`. Redis настраивается через `REDIS_ADDR` (по умолчанию `localhost:6379`), `REDIS_DB` (по умолчанию `0`) и `REDIS_PASSWORD`.

На запущенной тестовой базе примените миграции из корня проекта и запустите Gateway:

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.24.3
goose -dir ledger/migrations postgres "$DATABASE_URL" up
go -C gateway run ./cmd/gateway
```

Для отката последней миграции используйте `goose -dir ledger/migrations postgres "$DATABASE_URL" down`. Для проверки Ledger с тем же подключением запустите `FINANCE_INTEGRATION_TEST=1 go -C ledger test -race -v -run Integration` на отдельной тестовой базе.

Суммы в JSON передаются в рублях, например `450.25`. Расходы и бюджеты сохраняются после перезапуска. При превышении лимита API возвращает `409` и запись не создаётся.

```sh
api=http://127.0.0.1:8080/api
curl -fsS "$api/budgets" -H 'Content-Type: application/json' -d '{"category":"food","limit":700}'
curl -fsS "$api/transactions" -H 'Content-Type: application/json' -d '{"category":"food","amount":450.25,"date":"2026-12-12"}'
curl -fsS "$api/transactions"
curl -fsS "$api/reports/summary?from=2026-12-01&to=2026-12-31"
curl -fsS "$api/reports/summary?from=2026-12-01&to=2026-12-31"
```

Повторный отчёт использует кеш Redis с TTL 30 секунд. В логах появятся `report cache miss` и `report cache hit`. После изменения бюджета или расхода отчёт пересчитывается.

## 08 · Структура Ledger

В `ledger/domain` находятся модели, валидация и интерфейсы хранилищ. `ledger/internal/service` проверяет правило бюджета и координирует запись и кеш. В `ledger/internal/repository` находятся реализации для PostgreSQL и Redis. Фабрика `ledger.Open(ctx)` собирает сервис для Gateway, проверяет соединение с базой и возвращает функцию закрытия ресурсов. Миграции применяются отдельно.

## 09 · Отчёт и таймауты

`GET /api/reports/summary?from=2026-12-01&to=2026-12-31` возвращает суммы по категориям за период включительно, например `{"food":450.25}`. Даты задаются в формате `YYYY-MM-DD`. Ledger параллельно рассчитывает суммы по категориям и повторяет расчёт, если во время чтения изменились данные.

`HTTP_REQUEST_TIMEOUT` по умолчанию равен `2s`. Gateway передаёт контекст во все обращения к Ledger. При истечении времени возвращается `504` и `{"error":"request timed out"}`. Сценарий с коротким таймаутом проверяет `go -C gateway test -run TestReportTimeout ./...`.

## 10 · Пакетный импорт

`POST /api/transactions/bulk?workers=4` принимает JSON-массив до 1000 транзакций в формате одиночного POST. Число воркеров от 1 до 16. Индекс ошибки в ответе начинается с нуля.

```sh
curl -fsS "$api/transactions/bulk?workers=4" \
  -H 'Content-Type: application/json' \
  -d '[{"category":"books","amount":42.50,"date":"2026-12-12"},{"category":"food","amount":-1,"date":"2026-12-12"}]'
```

Ответ содержит `accepted`, `rejected` и `errors`. При таймауте возвращается `504` с частичной сводкой в `result`. Повторный импорт всего пакета может повторно сохранить уже принятые строки.

## 11 · Compose и автоматическое развёртывание

Из корня проекта создайте локальный `.env` на основе `.env.example`. Значение `DB_PASSWORD` должно быть пригодно для DSN. Для отдельной проверки шагов запуска:

§§`sh
docker compose up -d --wait db redis
docker compose run --build --rm migrate up
docker compose up -d --build --wait gateway
bash deploy/smoke.sh
§§`

Для сборки образа Ledger выполните `docker build -f ledger/Dockerfile -t go-finance-ledger .`. На этом этапе Ledger вызывается внутри Gateway, поэтому отдельный контейнер Ledger в Compose пока не запускается.

GitHub Actions проверяет Compose и выполняет HTTP-сценарий. Пуш в `main` запускает тот же набор проверок, затем workflow развёртывает соответствующий коммит в окружении `prod`. Том PostgreSQL переиспользуется между релизами. Пароль базы и ключ JWT создаются на сервере при первом развёртывании и остаются в закрытом файле окружения.

## 12 · Gateway и Ledger по gRPC

Gateway вызывает Ledger через `LEDGER_ADDR`. Compose задаёт `ledger:50051`, а при запуске процессов вне Compose используется `localhost:50051`. Ledger слушает `LEDGER_LISTEN` (по умолчанию `0.0.0.0:50051`) и использует `DATABASE_URL` и `REDIS_ADDR`. Порт gRPC остаётся внутри Compose. HTTP-порт на хосте задаётся `HTTP_PORT`, таймаут HTTP — `HTTP_REQUEST_TIMEOUT`.

```sh
cp .env.example .env
docker compose up -d --wait db
make migrate-up
make compose-up
bash deploy/smoke.sh
```

`make build` и `make test` собирают и проверяют Go-модули. `make logs` показывает журнал, `make compose-down` останавливает стенд. `make migrate-down` выполняет откат последней миграции.

Контракт находится в `proto/ledger/v1/ledger.proto`. Для регенерации установите `protoc` и плагины `go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.8` и `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1`, добавьте их в `PATH` и выполните `make proto`. В gRPC суммы передаются в копейках, в JSON API — в рублях. Основные статусы: `InvalidArgument → 400`, `FailedPrecondition → 409`, `DeadlineExceeded → 504`, прочие ошибки сервера → `500`.
