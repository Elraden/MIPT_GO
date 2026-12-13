## Gateway

Запуск:

`cd gateway`  
`go run .`

Сервер запускается на:

`http://localhost:8080`

При запуске Gateway вызывает `ledger.NewService(ctx)`. Фабрика Ledger подключается к PostgreSQL и Redis, создаёт репозитории и собирает сервис.

Gateway передаёт сервис в `api.NewHandler(svc)`. Вызов `defer cleanup()` закрывает соединения при выходе из `main`.

При успешном запуске в логах появляются `Ledger service initialized successfully` и `Gateway started on port 8080`.

## Ledger

Ledger содержит бизнес-логику приложения.

Ledger отвечает за:

- работу с PostgreSQL;
- хранение бюджетов и транзакций;
- проверку лимитов бюджета;
- формирование отчётов;
- кеширование отчётов в Redis.

### Структура Ledger

- `internal/domain` — сущности, их валидация и интерфейсы репозиториев.
- `internal/repository/pg` — работа с PostgreSQL.
- `internal/service` — бизнес-логика и проверка лимитов через интерфейсы репозиториев.
- `internal/cache/rediscache` — кеширование отчётов в Redis.
- `factory.go` — создание сервиса и подключение зависимостей.

HTTP-обработчики Gateway работают с Ledger через интерфейс `ledger.Service`.

## PostgreSQL

Для хранения бюджетов и транзакций используется PostgreSQL.

Запуск PostgreSQL через Docker:

`docker run --name cashcraft-postgres -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=cashapp -p 5433:5432 -d postgres:17-alpine`

### Переменная подключения

Для Bash:

`export DATABASE_URL="postgres://postgres:postgres@localhost:5433/cashapp?sslmode=disable"`

Если `DATABASE_URL` не задана, используются переменные:

`DB_HOST`  
`DB_PORT`  
`DB_USER`  
`DB_PASS`  
`DB_NAME`

## Миграции Goose

Миграции находятся в:

`ledger/migrations`

### Применить миграции:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" up`

### Проверить состояние миграций:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" status`

### Откатить последнюю миграцию:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" down`

Миграции необходимо применить перед первым запуском Gateway.

## Redis

Redis используется для кеширования результатов отчёта.

Запуск Redis через Docker:

`docker run -p 6379:6379 --name cashcraft-redis -d redis:7-alpine`

### Переменные окружения:

`REDIS_ADDR=localhost:6379`

`REDIS_DB=0`

`REDIS_PASSWORD=`

По умолчанию используется:

`localhost:6379`

и база Redis:

`0`

## Ping

`GET /ping`

#### Пример:

`curl http://localhost:8080/ping`

## Transactions

### Получить список транзакций:

`GET /api/transactions`

#### Пример:

`curl http://localhost:8080/api/transactions`

### Создать транзакцию:

`POST /api/transactions`

#### Пример:

`curl -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":450,"category":"Food","description":"Lunch","date":"2026-11-02"}'`

Транзакции сохраняются в PostgreSQL и не теряются после перезапуска Gateway.

Если сумма транзакций превышает установленный бюджет категории, сервер возвращает:

`409 Conflict`

Пример ответа:

`{"error":"budget exceeded"}`

### Пакетный импорт транзакций

`POST /api/transactions/bulk?workers=4`

Тело запроса — JSON-массив транзакций в том же формате, что и для одиночного POST. Параметр `workers` задаёт число воркеров от 1 до 64. По умолчанию их 4.

#### Пример запроса

```bash
curl -X POST "http://localhost:8080/api/transactions/bulk?workers=4" \
  -H "Content-Type: application/json" \
  -d '[
    {"amount":450,"category":"Food","description":"Lunch","date":"2026-11-02"},
    {"amount":0,"category":"Food","date":"2026-11-02"},
    {"amount":80,"category":"Transport","date":"2026-11-02"}
  ]'
```

#### Пример ответа при достаточном бюджете

```json
{
  "accepted": 2,
  "rejected": 1,
  "errors": [
    {"index": 1, "error": "amount must be > 0"}
  ]
}
```

Сервер возвращает `200 OK` и сводку даже при частичном отказе. `accepted` — число сохранённых транзакций, `rejected` — число отклонённых. Ошибки отсортированы по индексу в исходном массиве, начиная с нуля. При параллельной обработке порядок сохранения не гарантирован.

Для последовательной обработки можно передать `workers=1`.

```bash
curl -X POST "http://localhost:8080/api/transactions/bulk?workers=1" \
  -H "Content-Type: application/json" \
  -d '[{"amount":100,"category":"Food","date":"2026-11-03"}]'
```

Некорректный JSON, тело запроса другого формата или неверное значение `workers` дают `400 Bad Request`. При отмене или таймауте Gateway возвращает `504 Gateway Timeout` с телом `{"error":"request timeout"}`. Уже сохранённые транзакции остаются в базе, поэтому повторная отправка всего массива может создать дубликаты.

## Budgets

### Получить список бюджетов:

`GET /api/budgets`

#### Пример:

`curl http://localhost:8080/api/budgets`

### Создать или обновить бюджет:

`POST /api/budgets`

#### Пример:

`curl -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" \
  -d '{"category":"Food","limit":500}'`

Если бюджет для указанной категории уже существует, его лимит обновляется.

Бюджеты сохраняются в PostgreSQL.

## Reports

### Получить отчёт по расходам:

`GET /api/reports/summary`

Отчёт показывает сумму расходов по каждой категории за период, включая начальную и конечную даты.

Параметры:

`from` — начальная дата.

`to` — конечная дата.

Формат даты:

`YYYY-MM-DD`

#### Пример:

`curl "http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30"`

#### Пример ответа

```json
[
  {"category": "Food", "total": 460.75},
  {"category": "Transport", "total": 80}
]
```

Если расходов за период нет, сервер возвращает `[]`. При неверной дате или если `from` позже `to`, сервер возвращает `400 Bad Request`.

Ledger получает список категорий и для каждой запускает отдельную горутину. Пока идёт расчёт, каждые 400 мс в лог выводится `report calculation in progress`. После завершения или отмены расчёта тикер останавливается.

При первом запросе данные получаются из PostgreSQL и сохраняются в Redis на 30 секунд.

В логах:

`report cache miss`

Если выполнить тот же запрос повторно в течение 30 секунд:

`curl "http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30"`

данные будут получены из Redis.

В логах:

`report cache hit`

## Таймауты запросов

По умолчанию Gateway отводит 2 секунды на обработку каждого запроса. Для изменения таймаута поменяйте константу `requestTimeout` в `gateway/main.go` и перезапустите Gateway.

При превышении таймаута Gateway отменяет контекст запроса и возвращает `504 Gateway Timeout` с телом `{"error":"request timeout"}`. Ledger прекращает расчёт и не сохраняет частичный отчёт в Redis.

Для проверки можно временно задать `50 * time.Millisecond`. Выберите период без кешированного отчёта. Если расчёт займёт больше 50 мс, в логах появятся `report calculation cancelled: context deadline exceeded` и `report heartbeat stopped`.

## Пул соединений PostgreSQL

Для подключения к PostgreSQL используются настройки:

`MaxOpenConns = 10`

`MaxIdleConns = 5`

`ConnMaxLifetime = 30 минут`

## ТЕСТЫ

### Запуск тестов Ledger:

`cd ledger`  
`go test ./...`

### Запуск тестов Gateway:

`cd gateway`  
`go test ./...`

### Запуск с подробным выводом:

`go test ./... -v`

#### Покрытие Ledger:

`cd ledger`  
`go test ./... -coverprofile=cover-ledger.out`

`go tool cover -func=cover-ledger.out`

#### Покрытие Gateway API:

`cd gateway`  
`go test ./internal/api -coverprofile=cover-gateway.out`  
`go tool cover -func=cover-gateway.out`

### Текущее покрытие:

#### Ledger (domain): 100%

#### Ledger (service): 94.9%

#### Gateway API: 95.6%
