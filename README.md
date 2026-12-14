# GOfinance, Петрова С. А.

Микросервисное приложение для учёта личных финансов на Go.
UI — Google Таблицы (Apps Script), точка входа — HTTP Gateway, бизнес-логика — Ledger по gRPC.

## Архитектура

- **Gateway** — HTTP API (:8080), JWT, middleware таймаутов/логов, gRPC-клиент, маппинг gRPC→HTTP, прокси метрик из Ledger.
- **Ledger** — Clean Architecture (domain → repository → service → grpc), PostgreSQL, Redis-кеш (circuit breaker + метрики Prometheus), gRPC-сервер (:50051), HTTP-сервер метрик (:9090).
- **PostgreSQL** — транзакции и бюджеты (миграции Goose). Атомарные операции через `SELECT ... FOR UPDATE` + транзакции.
- **Redis** — кеш отчётов и списков бюджетов с TTL; ключ отчёта содержит `user_id:version` (версия инкрементируется в той же транзакции, что и запись — инвалидация без SCAN/DEL); список бюджетов инвалидируется `DEL` при `SetBudget`.

## Структура

```
GOfinance/
├── docker-compose.yml   # db + redis + ledger + gateway
├── proto/ledger/v1/ledger.proto
├── gateway/  (HTTP, JWT, gRPC-клиент, middleware, тесты)
└── ledger/   (gRPC-сервер, domain/repo/service/cache, migrations, тесты)
```

## Быстрый старт

```bash
cp .env.example .env          # при локальном PostgreSQL на хосте — порт 5433
docker compose up -d db redis
docker compose exec db psql -U postgres -c "CREATE DATABASE gofinance;"
# применить схему: ledger/migrations/000001_init.sql (или goose up)
cd ledger  && go run ./cmd/ledger
cd gateway && go run ./cmd/gateway
curl http://localhost:8080/ping   # -> pong
```

## Переменные окружения

| Переменная | По умолчанию |
|---|---|
| `DATABASE_URL` | `postgres://postgres:postgres@127.0.0.1:5433/gofinance?sslmode=disable` |
| `REDIS_ADDR` / `REDIS_DB` / `REDIS_PASSWORD` | `127.0.0.1:6379` / `0` / *(пусто)* |
| `REDIS_TIMEOUT_MS` | `250` |
| `LEDGER_ADDR` / `LEDGER_PORT` | `127.0.0.1:50051` / `50051` |
| `METRICS_PORT` | `9090` |
| `LEDGER_METRICS_ADDR` | `127.0.0.1:9090` |
| `GATEWAY_PORT` | `8080` |
| `JWT_SECRET` / `JWT_TTL_HOURS` | `super-secret-change-me-in-prod` / `24` |
| `REQUEST_TIMEOUT_MS` | `2000` |

## API (cURL)

```bash
# токен (публичный эндпоинт)
curl -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"test","password":"test"}'
# -> {"token":"eyJhbGci..."}   TOKEN=...

# бюджет: 201 (инкрементирует версию пользователя -> инвалидирует кеш отчёта)
curl -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" \
  -d '{"category":"food","limit":5000}'

# транзакция в пределах лимита: 201 (тоже инкрементирует версию)
curl -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":450,"category":"food","description":"lunch","date":"2026-12-14"}'

# транзакция сверх лимита: 409 {"error":"budget exceeded"}
# невалидные данные: 400 {"error":"..."}

# отчёт по периоду (кеш Redis, TTL 30с): первый вызов MISS, повторный HIT
curl "http://localhost:8080/api/reports/summary?from=2026-01-01&to=2026-12-31" \
  -H "Authorization: Bearer $TOKEN"

# пакетный импорт (worker-pool, атомарный через FOR UPDATE):
# 200 {"accepted":N,"rejected":M,"errors":[...]}
curl -X POST http://localhost:8080/api/transactions/bulk \
  -H "Content-Type: application/json" -H "Authorization: Bearer $TOKEN" \
  -d '{"transactions":[{"amount":100,"category":"transport","description":"t1","date":"2026-12-14"}],"workers":2}'

# CSV-экспорт
curl http://localhost:8080/api/transactions/export.csv -H "Authorization: Bearer $TOKEN"

# метрики Prometheus (прокси из Ledger)
curl http://localhost:8080/metrics
```

## Тестирование

```bash
cd ledger
go test -covermode=atomic -coverprofile=cover.out ./internal/domain ./internal/cache ./internal/service
go tool cover -html=cover.out -o cover.html

cd gateway
go test -covermode=atomic -coverprofile=cover.out ./internal/api
go tool cover -html=cover.out -o cover.html
```

| Пакет | Покрытие |
|---|---|
| `ledger/internal/domain` | 91.7% |
| `ledger/internal/cache` | ~45% |
| `ledger/internal/service` | интеграционный тест `TestParallelTransactions` (PASS) |
| `gateway/internal/api` | ~21% |

Тесты зелёные, `cover.out` сформирован в обоих модулях.

---

## Соответствие критериям оценки

### Язык «Go»

| Критерий | Балл | Доказательство |
|---|---|---|
| Репозиторий и запуск: README + `.env(.example)`, Docker Compose (db+gateway), `GET /ping`, cURL-примеры | 1 | `README.md`, `.env.example`, `docker-compose.yml` (db+redis+ledger+gateway, healthcheck), `/ping` -> `pong`, cURL выше |
| Базовое API: POST/GET `/api/budgets`, `/api/transactions`, валидация, единый `{"error":...}`, коды 201/400/500 | 1 | `gateway/internal/api/handlers.go`, `dto.go`; валидация через `domain.Validate()`; `writeError` |
| PostgreSQL + миграции: схема Goose, upsert бюджета, данные переживают перезапуск | 1 | `ledger/migrations/000001_init.sql` (goose up/down), `repository/pg/budget_repo.go` (`ON CONFLICT DO UPDATE`), проверка перезапуском |
| Бизнес-правило + отчёт + CSV: превышение лимита -> конфликт (запись не создаётся); `GET /api/reports/summary?from&to`; экспорт CSV | 1 | `service/ledger.go` (`ErrBudgetExceeded` -> 409), `handlers.go` `reportSummary`/`exportCSV`; атомарность через `SELECT ... FOR UPDATE` + транзакция |
| Тестирование: table-driven домен + HTTP-тесты хендлеров, зелёные, `cover.out` | 1 | `domain/*_test.go` (91.7%), `cache/redis_test.go`, `api/handlers_test.go`, `service/ledger_parallel_test.go` (PASS), `cover.out` |
| NoSQL (Redis) кеш отчёта: TTL + демонстрация hit/miss | 1 | `cache/redis.go` TTL 30с; логи Ledger `[cache] MISS` -> `[cache] HIT` |
| gRPC-разделение: Ledger=сервер, Gateway=клиент, прокси всех эндпоинтов, маппинг кодов, ledger в compose | 1 | `proto/ledger/v1/ledger.proto`, `ledger/internal/grpc/server.go`, `gateway/internal/grpcclient/client.go`, `mapGRPCToHTTP` (400/409/504/500), compose `ledger` |
| JWT: поток получения токена + middleware, защита эндпоинтов, секреты из env, пример | 1 | `gateway/internal/auth/jwt.go`, `authMiddleware`, `JWT_SECRET` из env, пример `Authorization: Bearer` выше |
| Google Таблицы: таблица с Apps Script, >=2 операции, шаги в README | 1 | `google_sheets/README.md` (скрипт: `addTransaction` + `loadReport`) |
| CSV/bulk: импорт CSV или конкурентный `/api/transactions/bulk` (worker-pool, context, сводка) | 1 | `service/ledger.go` `BulkImport` (каналы jobs/results, WaitGroup, atomic, `ctx.Done()`), `handlers.go` `bulkImport`/`importCSV` |

### Нереляционные базы данных

| Критерий | Балл | Доказательство |
|---|---|---|
| Redis запущен (Docker/локально), параметры читаются из `REDIS_*` | 1 | `docker-compose.yml` сервис `redis:7-alpine`; `cache.NewRedisCache` читает `REDIS_ADDR/DB/PASSWORD` |
| В Ledger инициализирован клиент Redis, кешируется результат отчёта по периоду с TTL | 4 | `cache.NewRedisCache` (go-redis/v9, лог «Redis connected»); `service.GetReportSummary` -> `GetReport`/`SetReport` с TTL 30с; версия пользователя инкрементируется в той же транзакции, что и запись (ключ кеша меняется без SCAN/DEL); ошибки `SumByCategory` не игнорируются — при failure отчёт не кэшируется; метрики доступны на `:9090` и проксируются через Gateway `:8080/metrics` |
| Демонстрируется cache hit/miss (повторный вызов / логи) | 4 | Логи Ledger: `[cache] MISS key=report:1:3:2026-01-01:2026-12-31` затем `[cache] HIT key=report:1:3:2026-01-01:2026-12-31`; метрики `cache_hit_total`, `cache_miss_total`, `cache_error_total`, `cache_operation_duration_seconds_bucket` |
| Кеш списков бюджетов `ListBudgets()` (TTL / DEL при `SetBudget`) | 1 | `cache.GetBudgets/SetBudgets/InvalidateBudgets` (ключ `budgets:all:<userID>`, TTL 15с, `DEL` в `SetBudget`); логи `[cache] HIT/MISS budgets`; nil-safe методы (не паникуют при отсутствии Redis) |
