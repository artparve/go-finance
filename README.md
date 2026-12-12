# Go Finance

Учебное приложение для учёта расходов. Требуется Go 1.22+. Команды выполняются из корня проекта.

## 01 · CLI

`go -C intro run . one "two words"` выводит пользователя, аргументы и версию Go.

## 02 · Gateway и Ledger

Запусти демонстрацию в памяти командой `go -C ledger run ./cmd/ledger`. Для HTTP запусти `go -C gateway run ./cmd/gateway`, затем во втором терминале `curl.exe http://127.0.0.1:8080/ping`. Ожидается pong.
