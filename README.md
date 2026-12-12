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
