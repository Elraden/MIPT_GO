## Запуск через Docker Compose

Команды выполняются из корня проекта в PowerShell. Нужны Docker Compose, GNU Make и Goose. Gateway принимает HTTP-запросы и вызывает Ledger по gRPC. Ledger работает с PostgreSQL и Redis.

### Переменные окружения Compose

Скопируйте `.env.example` в `.env` перед первым запуском. Если порт `8080` занят, задайте `GATEWAY_PORT=8081` в `.env` или выполните `$env:GATEWAY_PORT = "8081"` в текущем окне PowerShell.

| Переменная | Значение по умолчанию | Назначение |
| --- | --- | --- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD` | `postgres`, `postgres` | Пользователь и пароль локальной БД |
| `POSTGRES_DB` | `cashapp` | Имя базы |
| `DB_PORT` | `5434` | Порт PostgreSQL на компьютере |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5434/cashapp?sslmode=disable` | Goose на компьютере |
| `LEDGER_DATABASE_URL` | `postgres://postgres:postgres@db:5432/cashapp?sslmode=disable` | Compose передаёт этот адрес в `DATABASE_URL` контейнера Ledger |
| `MIGRATE_DB` | `compose` | При значении `external` команда миграции использует уже запущенную БД |
| `LEDGER_PORT` | `50051` | Порт gRPC-сервера |
| `LEDGER_ADDR` | `ledger:50051` | Адрес Ledger для Gateway в сети Compose |
| `REQUEST_TIMEOUT` | `2s` | Таймаут HTTP-запроса и вызова gRPC |
| `REDIS_ADDR` | `redis:6379` | Кеш отчётов |
| `GATEWAY_PORT` | `8080` | Порт Gateway на компьютере |

### 1. Подготовить окружение и запустить сервисы

```powershell
Copy-Item .env.example .env
make migrate-up
make compose-up
docker compose ps
```

Если меняете параметры PostgreSQL, обновите обе строки подключения в `.env`. Порт в `LEDGER_ADDR` должен совпадать с `LEDGER_PORT`.

`make migrate-up` запускает `db`, ждёт статуса `healthy` и применяет миграции Goose. Команда `make migrate-down` откатывает последнюю миграцию.

`make compose-up` собирает образы и запускает стенд. Для запуска по шагам после миграций выполните `docker compose up -d ledger`, затем `docker compose up -d gateway`. Проверьте логи командой `make logs`. Ledger должен вывести `Ledger gRPC listening on 0.0.0.0:50051`, а Gateway — `Connected to Ledger at ledger:50051`.

### 2. Проверить API

```powershell
$base = "http://$(docker compose port gateway 8080)"
curl.exe "$base/ping"
docker compose exec gateway wget -qO- http://localhost:8080/ping
```

Обе команды должны вернуть `pong`. Следующие запросы проверяют бюджеты, одиночный и пакетный импорт и отчёт на новой базе.

```powershell
'{"category":"Food","limit":500}' | curl.exe "$base/api/budgets" -H "Content-Type: application/json" --data-binary '@-'
curl.exe "$base/api/budgets"
'{"amount":450,"category":"Food","description":"Lunch","date":"2026-11-02"}' | curl.exe "$base/api/transactions" -H "Content-Type: application/json" --data-binary '@-'
'[{"amount":10,"category":"Food","date":"2026-11-02"},{"amount":0,"category":"Food","date":"2026-11-02"}]' | curl.exe "$base/api/transactions/bulk?workers=4" -H "Content-Type: application/json" --data-binary '@-'
curl.exe "$base/api/transactions"
curl.exe "$base/api/reports/summary?from=2026-11-01&to=2026-11-30"
```

Пакетный импорт примет одну транзакцию и отклонит вторую. В отчёте сумма по категории `Food` составит 460.

Остановить проект можно командой `make compose-down`. Данные PostgreSQL сохранятся в томе `pgdata`.

### Сборка образов по отдельности

```powershell
docker build -t cashcraft-gateway ./gateway
docker build -t cashcraft-ledger ./ledger
```

### Проверка Gateway через docker run

После `make migrate-up` можно запустить Gateway вручную. Для этого примера нужны собранный образ Gateway и свободный порт `8080`.

```powershell
docker compose up -d ledger
$network = (docker compose config --format json | ConvertFrom-Json).networks.default.name
docker run --rm -d --name cashcraft-gateway-test --network $network -p 127.0.0.1:8080:8080 `
  -e "LEDGER_ADDR=ledger:50051" cashcraft-gateway
curl.exe http://localhost:8080/ping
docker stop cashcraft-gateway-test
docker compose down
```

## Gateway

Для запуска без Compose сначала подготовьте PostgreSQL, миграции и Redis по инструкциям ниже. В первом терминале задайте `DATABASE_URL` для локальной базы и выполните `go run ./ledger/cmd/ledger`. Во втором терминале выполните `go run ./gateway`. По умолчанию Gateway подключается к `localhost:50051` и слушает `http://localhost:8080`.

При запуске Gateway ждёт ответа gRPC Health до 15 секунд. Запрос `GET /ping` тоже проверяет Ledger и при успехе возвращает `pong`.

| Статус gRPC | Статус HTTP |
| --- | --- |
| `InvalidArgument` | 400 |
| `FailedPrecondition`, `Aborted` | 409 |
| `DeadlineExceeded`, `Canceled` | 504 |
| Остальные ошибки | 500 |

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
- `cmd/ledger` — запуск gRPC-сервера.
- `internal/grpcserver` — передача вызовов в сервис Ledger.

### Контракт gRPC

Файл `proto/ledger/v1/ledger.proto` описывает методы для бюджетов, транзакций, отчёта и пакетного импорта. Для изменения контракта установите `protoc` и два Go-плагина. Каталог с плагинами должен быть в `PATH`.

```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
make proto
```

Команда `make proto` обновляет Go-код в `gateway/ledger/v1` и `ledger/ledger/v1`. Для обычной сборки повторная генерация не нужна. Команда `make build` собирает оба бинарных файла в `bin/`.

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

Миграции необходимо применить перед первым запуском Ledger.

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

По умолчанию Gateway отводит 2 секунды на обработку каждого запроса. Gateway передаёт контекст запроса в Ledger по gRPC. Для изменения таймаута задайте `REQUEST_TIMEOUT` в `.env` и выполните `docker compose up -d gateway`.

При превышении таймаута Gateway отменяет контекст запроса и возвращает `504 Gateway Timeout` с телом `{"error":"request timeout"}`. Ledger прекращает расчёт и не сохраняет частичный отчёт в Redis.

Для проверки можно временно задать `REQUEST_TIMEOUT=50ms`. При отмене расчёта в логах Ledger появятся `report calculation cancelled` и `report heartbeat stopped`. После проверки верните `2s` и повторно выполните `docker compose up -d gateway`.

## Пул соединений PostgreSQL

Для подключения к PostgreSQL используются настройки:

`MaxOpenConns = 10`

`MaxIdleConns = 5`

`ConnMaxLifetime = 30 минут`

## ТЕСТЫ

Из корня проекта выполните `make test` для обоих модулей. Для интеграционных тестов дополнительно задайте `$env:LEDGER_TEST_ADDR = "localhost:50051"` перед запуском. Используйте отдельный тестовый Ledger с применёнными миграциями, так как тесты создают бюджеты и транзакции.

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

#### Gateway API: 95.7%
