# CashCraft · Система аналитики личных трат

Автор: Сергей Морозов ([Elraden](https://github.com/Elraden)).

## Запуск через Docker Compose

Gateway принимает HTTP-запросы от Google Таблиц и других клиентов. Он вызывает Auth и Ledger по gRPC. Auth регистрирует пользователей и выдаёт JWT. Ledger ведёт бюджеты и расходы в PostgreSQL, кеширует отчёты и списки бюджетов в Redis и работает с CSV.

Выполняйте команды из корня проекта. Понадобятся Docker с Compose v2 и поддержкой `--wait`, GNU Make и Goose. Для примеров под Linux нужны Bash, OpenSSL, curl и jq.

### Переменные окружения Compose

По умолчанию Gateway доступен по адресу `http://localhost:8080`.

| Переменная                           | Значение по умолчанию                                                 | Назначение                                                             |
| ------------------------------------ | --------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD` | `postgres`, `postgres`                                                | Пользователь и пароль локальной БД                                     |
| `POSTGRES_DB`                        | `cashapp`                                                             | Имя базы                                                               |
| `DB_PORT`                            | `5434`                                                                | Порт PostgreSQL на компьютере                                          |
| `DATABASE_URL`                       | `postgres://postgres:postgres@localhost:5434/cashapp?sslmode=disable` | Goose на компьютере                                                    |
| `LEDGER_DATABASE_URL`                | `postgres://postgres:postgres@db:5432/cashapp?sslmode=disable`        | Compose передаёт этот адрес в `DATABASE_URL` контейнеров Auth и Ledger |
| `MIGRATE_DB`                         | `compose`                                                             | При значении `external` команда миграции использует уже запущенную БД  |
| `LEDGER_PORT`                        | `50051`                                                               | Порт gRPC-сервера                                                      |
| `METRICS_PORT`                       | `9091`                                                                | HTTP-порт метрик Ledger, доступный в Compose на `127.0.0.1`             |
| `LEDGER_ADDR`                        | `ledger:50051`                                                        | Адрес Ledger для Gateway в сети Compose                                |
| `AUTH_PORT`                          | `50052`                                                               | Порт gRPC-сервера Auth                                                 |
| `AUTH_ADDR`                          | `auth:50052`                                                          | Адрес Auth для Gateway в сети Compose                                  |
| `JWT_SECRET`                         | Задайте перед запуском                                                | Общий случайный ключ подписи, минимум 32 байта                         |
| `JWT_TTL`                            | `1h`                                                                  | Срок действия токена                                                   |
| `REQUEST_TIMEOUT`                    | `2s`                                                                  | Таймаут HTTP-запроса и вызова gRPC                                     |
| `REDIS_ADDR`                         | `redis:6379`                                                          | Адрес Redis внутри Compose                                             |
| `REDIS_DB`                           | `0`                                                                   | Номер базы Redis                                                       |
| `REDIS_PASSWORD`                     | пусто                                                                 | Необязательный пароль для Redis и Ledger                               |
| `GATEWAY_PORT`                       | `8080`                                                                | Порт Gateway на компьютере                                             |

### 1. Подготовить окружение и запустить сервисы

**Linux**

Если уже установлены Docker Compose и Go, установите остальные инструменты.

```bash
sudo apt-get update
sudo apt-get install -y make openssl curl jq
go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

Создайте `.env` и сгенерируйте ключ, если он ещё не задан.

```bash
(
    set -e
    umask 077
    [ -f .env ] || cp .env.example .env
    if ! grep -Eq '^JWT_SECRET=.+' .env; then
        secret=$(openssl rand -hex 48)
        sed -i '/^JWT_SECRET=/d' .env
        printf '\nJWT_SECRET=%s\n' "$secret" >> .env
    fi
)
```

**Windows**

```
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
if (-not (Select-String -Path .env -Pattern '^JWT_SECRET=.+' -Quiet)) {
    $bytes = New-Object byte[] 48
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    $lines = Get-Content .env | Where-Object { $_ -notmatch '^JWT_SECRET=' }
    $lines + ("JWT_SECRET=" + [Convert]::ToBase64String($bytes)) | Set-Content -Encoding ASCII .env
}
```

**Запуск в Linux и Windows**

Если меняете параметры PostgreSQL, обновите обе строки подключения в `.env`. Порт в `LEDGER_ADDR` должен совпадать с `LEDGER_PORT`.

```sh
docker compose config --quiet
make migrate-up
make compose-up
docker compose ps
```

`make migrate-up` запускает PostgreSQL, ждёт статуса `healthy` и применяет миграции Goose. Они создают таблицы пользователей, бюджетов и расходов.

`make compose-up` собирает образы и запускает стенд вместе с Redis. Для запуска по шагам после миграций выполните `docker compose up -d redis auth ledger`, затем `docker compose up -d gateway`. Чтобы проверить работу без кеша, на остановленном стенде после миграций запустите только `docker compose up -d gateway`. Compose запустит PostgreSQL, Auth и Ledger как зависимости Gateway.

Проверьте логи командой `make logs`. При стандартных настройках Ledger выведет `Ledger gRPC listening on 0.0.0.0:50051`, а Gateway — `Connected to Ledger at ledger:50051`.

### 2. Проверить API

**Linux**

```bash
base="http://$(docker compose port gateway 8080)"
curl "$base/ping"
docker compose exec gateway wget -qO- http://localhost:8080/ping
```

**Windows**

```
$base = "http://$(docker compose port gateway 8080)"
curl.exe "$base/ping"
docker compose exec gateway wget -qO- http://localhost:8080/ping
```

Обе команды должны вернуть `pong`. Регистрация и вход открыты, как и проверка `/ping`. Все финансовые операции требуют заголовок `Authorization: Bearer <JWT>`. Используйте тестовый email и пароль длиной от 8 до 72 байт. При повторном запуске пропустите регистрацию.

**Linux**

```bash
credentials='{"email":"demo@example.org","password":"demo-local-2026"}'
curl -fsS "$base/api/auth/register" -H "Content-Type: application/json" -d "$credentials" | jq '{token_type, expires_in}'
TOKEN=$(curl -fsS "$base/api/auth/login" -H "Content-Type: application/json" -d "$credentials" | jq -er '.access_token')
auth="Authorization: Bearer $TOKEN"
```

**Windows**

```
$credentials = '{"email":"demo@example.org","password":"demo-local-2026"}'
$credentials | curl.exe "$base/api/auth/register" -H "Content-Type: application/json" --data-binary '@-'
$session = $credentials | curl.exe "$base/api/auth/login" -H "Content-Type: application/json" --data-binary '@-' | ConvertFrom-Json
$auth = "Authorization: Bearer $($session.access_token)"
```

Регистрация возвращает `201`, повторный email — `409`, успешный вход — `200`. В ответе есть `access_token`, `token_type` и `expires_in` в секундах. С истёкшим или неверным токеном API отвечает `401`. Для продолжения снова войдите.

Следующие команды проверяют запись и чтение данных нового пользователя.

**Linux**

```bash
curl "$base/api/budgets" -H "$auth" -H "Content-Type: application/json" -d '{"category":"Food","limit":500}'
curl "$base/api/budgets" -H "$auth"
curl "$base/api/transactions" -H "$auth" -H "Content-Type: application/json" -d '{"amount":450,"category":"Food","description":"Lunch","date":"2026-11-02"}'
curl "$base/api/transactions/bulk?workers=4" -H "$auth" -H "Content-Type: application/json" -d '[{"amount":10,"category":"Food","date":"2026-11-02"},{"amount":0,"category":"Food","date":"2026-11-02"}]'
curl "$base/api/transactions" -H "$auth"
curl "$base/api/reports/summary?from=2026-11-01&to=2026-11-30" -H "$auth"
```

**Windows**

```
'{"category":"Food","limit":500}' | curl.exe "$base/api/budgets" -H "$auth" -H "Content-Type: application/json" --data-binary '@-'
curl.exe "$base/api/budgets" -H "$auth"
'{"amount":450,"category":"Food","description":"Lunch","date":"2026-11-02"}' | curl.exe "$base/api/transactions" -H "$auth" -H "Content-Type: application/json" --data-binary '@-'
'[{"amount":10,"category":"Food","date":"2026-11-02"},{"amount":0,"category":"Food","date":"2026-11-02"}]' | curl.exe "$base/api/transactions/bulk?workers=4" -H "$auth" -H "Content-Type: application/json" --data-binary '@-'
curl.exe "$base/api/transactions" -H "$auth"
curl.exe "$base/api/reports/summary?from=2026-11-01&to=2026-11-30" -H "$auth"
```

Пакетный импорт примет одну транзакцию и отклонит вторую. В отчёте сумма по категории `Food` составит 460.

Остановить проект вместе с туннелем можно командой `make compose-down`. Данные PostgreSQL сохранятся в томе `pgdata`.

### Сборка образов по отдельности

```sh
docker build -f auth/Dockerfile -t cashcraft-auth .
docker build -f gateway/Dockerfile -t cashcraft-gateway .
docker build -f ledger/Dockerfile -t cashcraft-ledger .
```

## Google Таблицы

Для демонстрации без собственного домена можно запустить [Cloudflare Quick Tunnel](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/). Через временный HTTPS-адрес будет доступен Gateway, включая регистрацию.

```sh
docker compose --profile public up -d tunnel
docker compose logs -f tunnel
```

Дождитесь `Registered tunnel connection` и скопируйте адрес вида `https://….trycloudflare.com`. Выйдите из просмотра логов по Ctrl+C. При перезапуске туннеля адрес меняется. Команда `docker compose --profile public stop tunnel` закрывает доступ из интернета.

1. Создайте пустую личную Google Таблицу и откройте «Расширения → Apps Script».
2. Замените содержимое `Code.gs` кодом из [sheets/Code.gs](sheets/Code.gs). Сохраните, выберите функцию `setup`, нажмите «Выполнить» и разрешите доступ. Перезагрузите таблицу.
3. Откройте «CashCraft → Войти или зарегистрироваться». Укажите HTTPS-адрес без `/api`, email и пароль. Токен хранится в [свойствах пользователя](https://developers.google.com/apps-script/reference/properties/properties-service). Пароль в таблицу не записывается.
4. На листе «Бюджеты» укажите в строке 2 категорию Food и лимит 500. Установите флажок «Отправить» и дождитесь статуса «Бюджет обновлён».
5. На листе «Траты» заполните дату, категорию Food, сумму 125,25 и описание. Установите флажок. После успешной записи в статусе появится номер транзакции. Для новой траты используйте новую строку.
6. На листе «Отчёт» задайте даты в B1 и D1. Выберите «CashCraft → Обновить отчёт». Если за период была только эта трата, итог составит 125,25 и доля лимита — 25,05%.
7. Когда токен истечёт, войдите повторно. Для удаления токена выберите «CashCraft → Выйти».

Используйте личную таблицу без других редакторов. [Установленный триггер](https://developers.google.com/apps-script/guides/triggers/installable) отправляет запросы от имени создавшего его пользователя. Скрипту нужен доступ к внешним запросам через [UrlFetchApp](https://developers.google.com/apps-script/reference/url-fetch/url-fetch-app).

## Gateway

Для запуска без Compose подготовьте PostgreSQL и примените миграции. Для кеширования дополнительно запустите [Redis](#redis). Задайте одинаковый `JWT_SECRET` в трёх терминалах и `DATABASE_URL` для Auth и Ledger. Запустите из корня `go run ./auth`, `go run ./ledger/cmd/ledger`, затем `go run ./gateway`. По умолчанию Gateway подключается к Auth на `localhost:50052` и Ledger на `localhost:50051`, слушает `http://localhost:8080`.

При запуске Gateway ждёт ответа gRPC Health до 15 секунд для каждого сервиса. Запрос `GET /ping` тоже проверяет Ledger и при успехе возвращает `pong`.

| Статус gRPC                                      | Статус HTTP |
| ------------------------------------------------ | ----------- |
| `InvalidArgument`                                | 400         |
| `Unauthenticated`                                | 401         |
| `AlreadyExists`, `FailedPrecondition`, `Aborted` | 409         |
| `DeadlineExceeded`, `Canceled`                   | 504         |
| Остальные ошибки                                 | 500         |

## Ledger

Ledger содержит бизнес-логику приложения.

Ledger отвечает за:

- работу с PostgreSQL;
- хранение бюджетов и транзакций;
- проверку лимитов бюджета;
- формирование отчётов;
- кеширование отчётов и списков бюджетов в Redis.

### Структура Ledger

- `internal/domain` — сущности, их валидация и интерфейсы репозиториев.
- `internal/repository/pg` — работа с PostgreSQL.
- `internal/service` — бизнес-логика и проверка лимитов через интерфейсы репозиториев.
- `internal/cache/rediscache` — чтение и запись списков в Redis в формате JSON.
- `internal/metrics` — сбор метрик кеша и HTTP-обработчик `/metrics`.
- `factory.go` — создание сервиса и подключение зависимостей.
- `cmd/ledger` — запуск gRPC-сервера.
- `cmd/demo` — запись демонстрационных данных в аккаунт из `DEMO_TOKEN`. Для запуска нужны действующий токен без префикса Bearer, `JWT_SECRET` и доступ к PostgreSQL.
- `internal/grpcserver` — передача вызовов в сервис Ledger.

### Контракт gRPC

Файл `proto/ledger/v1/ledger.proto` описывает методы для бюджетов, транзакций, отчёта и пакетного импорта, а также CSV. Файл `proto/auth/v1/auth.proto` описывает регистрацию и вход. Для изменения контракта установите `protoc` и два Go-плагина. Каталог с плагинами должен быть в `PATH`.

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
make proto
```

Команда `make proto` обновляет Go-код в `auth/auth/v1`, `gateway/ledger/v1` и `ledger/ledger/v1`. Для обычной сборки повторная генерация не нужна. Команда `make build` собирает три бинарных файла в `bin/`.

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

Миграции находятся в `ledger/migrations`. Перед запуском Auth и Ledger примените все доступные миграции. Для версионирования кеша бюджетов нужна колонка `users.budget_version` из [миграции 00004](ledger/migrations/00004_add_budget_version.sql).

### Применить миграции:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" up`

### Проверить состояние миграций:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" status`

### Откатить последнюю миграцию:

`goose -dir ./ledger/migrations postgres "$DATABASE_URL" down`

В Compose ту же операцию выполняет `make migrate-down`. Откат миграции `00003_users` удаляет таблицу пользователей и восстанавливает уникальность категорий бюджетов для всей базы.

## Redis

При запуске Ledger проверяет соединение с Redis командой `PING` через `go-redis/v9`. При успехе в лог попадает `redis connected successfully` с адресом и номером базы. Если Redis недоступен, Ledger пишет `redis unavailable, continue with Postgres` и продолжает работу с PostgreSQL. После восстановления Redis следующие запросы снова используют кеш без перезапуска Ledger.

Если в `.env` указан `REDIS_PASSWORD`, его используют сервер Redis, проверка готовности и клиент Ledger.

Для отдельного запуска Redis без Compose выполните `docker run -p 127.0.0.1:6379:6379 --name cashcraft-redis -d redis:7-alpine`. По умолчанию локальный Ledger использует `REDIS_ADDR=localhost:6379`, `REDIS_DB=0` и пустой пароль.

### Ключи и версии данных

| Данные                   | Ключ                                             | TTL       |
| ------------------------ | ------------------------------------------------ | --------- |
| Суммы расходов за период | `report:summary:<user_id>:<version>:<from>:<to>` | 30 секунд |
| Список бюджетов          | `budgets:all:<user_id>:<version>`                | 20 секунд |

Ledger берёт идентификатор пользователя из проверенного JWT и перед каждым чтением кеша запрашивает актуальную версию в таблице `users` PostgreSQL. При промахе Ledger получает данные из PostgreSQL и сохраняет их в Redis в формате JSON.

У каждого пользователя две независимые версии. Запись расхода увеличивает `report_version`, а создание или обновление бюджета увеличивает `budget_version`. Ledger меняет версию в той же транзакции PostgreSQL, в которой сохраняет данные. Проверка лимита при записи расхода также выполняется в PostgreSQL.

После фиксации изменения все реплики Ledger при следующем чтении используют новый ключ. Даже если другая реплика позже запишет устаревший список под прежним ключом, новые запросы его не прочитают. Старые ключи удаляются по истечении TTL.

### Таймауты Redis

| Операция | Таймаут |
| --- | ---: |
| Проверка `PING` при запуске | 300 мс |
| Установка соединения | 100 мс |
| Ожидание соединения из пула | 30 мс |
| Чтение из сокета или запись в сокет | 50 мс на каждую операцию |
| Контекст отдельной команды `GET` или `SET` | 100 мс |

Настройки клиента заданы в [ledger/cache.go](ledger/cache.go). Ledger выполняет одну попытку подключения (`DialerRetries: 1`) и отключает повторы команд (`MaxRetries: -1`). Для [каждой команды кеша](ledger/internal/cache/rediscache/list.go) Ledger создаёт дочерний контекст на 100 мс. Если родительский запрос отменён раньше, команда тоже отменяется.

При ошибке чтения из Redis Ledger обращается к PostgreSQL. При ошибке записи в кеш Ledger возвращает уже полученные данные. Если истёк общий [таймаут запроса](#таймауты-запросов), Gateway отвечает `504 Gateway Timeout`.

### Проверка кеша

После входа из раздела «Проверить API» выполните команды в том же терминале. При двух запросах подряд используйте один аккаунт и один период. Для первого запроса без кеша выберите период, который не запрашивали последние 30 секунд.

**Linux**

```bash
url="$base/api/reports/summary?from=2026-12-01&to=2026-12-31&details=true"
curl -fsS "$url" -H "$auth"
curl -fsS "$url" -H "$auth"
docker compose logs ledger | grep -E 'report cache|budgets cache' | tail -n 4
```

**Windows**

```
$url = "$base/api/reports/summary?from=2026-12-01&to=2026-12-31&details=true"
curl.exe -fsS "$url" -H "$auth"
curl.exe -fsS "$url" -H "$auth"
docker compose logs ledger | Select-String 'report cache|budgets cache' | Select-Object -Last 4
```

Расширенный отчёт запрашивает суммы расходов и бюджеты. При пустом кеше ожидаются `report cache miss` и `budgets cache miss`, затем `report cache hit` и `budgets cache hit`. Список бюджетов общий для всех периодов пользователя, поэтому даже для нового периода возможен `budgets cache hit`.

Измените лимит через лист «Бюджеты» или `POST /api/budgets`. Увеличится только `budget_version`. Первый запрос списка по новому ключу даст `budgets cache miss`, а повторный в течение 20 секунд — `budgets cache hit`.

**Linux**

```bash
curl -fsS "$base/api/budgets" -H "$auth"
curl -fsS "$base/api/budgets" -H "$auth"
docker compose logs ledger | grep -E 'budgets cache' | tail -n 2
```

**Windows**

```
curl.exe -fsS "$base/api/budgets" -H "$auth"
curl.exe -fsS "$base/api/budgets" -H "$auth"
docker compose logs ledger | Select-String 'budgets cache' | Select-Object -Last 2
```

### Метрики кеша

После проверки кеша откройте [http://localhost:9091/metrics](http://localhost:9091/metrics). Если изменили `METRICS_PORT`, подставьте выбранный порт. Каждый экземпляр Ledger публикует собственные метрики в формате Prometheus. Строки с конкретными значениями меток появляются после первой соответствующей операции.

| Метрика | Что показывает |
| --- | --- |
| `cashcraft_cache_requests_total` | Число чтений по результату `result` — попадание (`hit`), промах (`miss`) или ошибка (`error`) |
| `cashcraft_cache_operation_duration_seconds` | Гистограмма длительности операций в секундах с меткой `operation` для чтения (`get`) и записи (`set`) |

Метка `cache` разделяет отчёты (`reports`) и бюджеты (`budgets`). Чтобы увидеть счётчики и количество замеров без всех интервалов гистограммы, выполните одну из команд.

**Linux**

```bash
curl -fsS http://localhost:9091/metrics | grep -E '^cashcraft_cache_(requests_total|operation_duration_seconds_count)'
```

**Windows**

```
curl.exe -fsS http://localhost:9091/metrics | Select-String '^cashcraft_cache_(requests_total|operation_duration_seconds_count)'
```

## Ping

`GET /ping`

#### Пример:

`curl http://localhost:8080/ping`

В примерах для Bash используется `TOKEN` из раздела «Проверить API».

## Transactions

### Получить список транзакций:

`GET /api/transactions`

#### Пример:

`curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/transactions`

### Создать транзакцию:

`POST /api/transactions`

#### Пример:

`curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/transactions \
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
curl -X POST -H "Authorization: Bearer $TOKEN" "http://localhost:8080/api/transactions/bulk?workers=4" \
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
    "errors": [{ "index": 1, "error": "amount must be > 0" }]
}
```

Сервер возвращает `200 OK` и сводку даже при частичном отказе. `accepted` — число сохранённых транзакций, `rejected` — число отклонённых. Ошибки отсортированы по индексу в исходном массиве, начиная с нуля. При параллельной обработке порядок сохранения не гарантирован.

Для последовательной обработки можно передать `workers=1`.

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" "http://localhost:8080/api/transactions/bulk?workers=1" \
  -H "Content-Type: application/json" \
  -d '[{"amount":100,"category":"Food","date":"2026-11-03"}]'
```

Некорректный JSON, тело запроса другого формата или неверное значение `workers` дают `400 Bad Request`. При отмене или таймауте Gateway возвращает `504 Gateway Timeout` с телом `{"error":"request timeout"}`. Уже сохранённые транзакции остаются в базе, поэтому повторная отправка всего массива может создать дубликаты.

### Импорт и экспорт CSV

В теле `POST /api/transactions/import.csv` передайте файл UTF-8 с разделителем-запятой и заголовком. Поля `amount`, `category` и `date` обязательны. Колонка `description` необязательна. Десятичный разделитель — точка. Максимальный размер тела запроса — 3 МиБ.

```csv
amount,category,description,date
12.50,Transport,Bus,2026-11-02
0,Food,Invalid,2026-11-03
```

**Linux**

```bash
curl "$base/api/transactions/import.csv" -H "$auth" -H "Content-Type: text/csv" --data-binary '@transactions.csv'
curl "$base/api/transactions/export.csv" -H "$auth" -o expenses.csv
```

**Windows**

```
curl.exe "$base/api/transactions/import.csv" -H "$auth" -H "Content-Type: text/csv" --data-binary '@transactions.csv'
curl.exe "$base/api/transactions/export.csv" -H "$auth" -o expenses.csv
```

Сохраните пример как `transactions.csv` перед запуском. При достаточном бюджете импорт вернёт `{"accepted":1,"rejected":1,"errors":[{"index":1,"error":"amount must be > 0"}]}`. Индекс считается с нуля без строки заголовка. При повреждённой структуре CSV сервер возвращает `400` до начала записи. Экспорт содержит только транзакции текущего пользователя.

## Budgets

### Получить список бюджетов:

`GET /api/budgets`

#### Пример:

`curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets`

### Создать или обновить бюджет:

`POST /api/budgets`

#### Пример:

`curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets \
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

`curl -H "Authorization: Bearer $TOKEN" "http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30"`

#### Пример ответа

```json
[
    { "category": "Food", "total": 460.75 },
    { "category": "Transport", "total": 80 }
]
```

Если расходов за период нет, сервер возвращает `[]`. При неверной дате или если `from` позже `to`, сервер возвращает `400 Bad Request`.

Для общего итога и доли бюджета добавьте `details=true`. В примере ниже учтены расходы из раздела быстрой проверки до импорта CSV.

**Linux**

```bash
curl "$base/api/reports/summary?from=2026-11-01&to=2026-11-30&details=true" -H "$auth"
```

**Windows**

```
curl.exe "$base/api/reports/summary?from=2026-11-01&to=2026-11-30&details=true" -H "$auth"
```

```json
{
    "total": 460,
    "categories": [
        { "category": "Food", "total": 460, "budget": 500, "percent": 92 }
    ]
}
```

Процент равен расходам за выбранный период, делённым на текущий лимит категории и умноженным на 100. Если лимит не задан, `budget` и `percent` равны `null`. Сам лимит при записи проверяется по всем расходам категории пользователя за всё время.

Ledger получает список категорий и для каждой запускает отдельную горутину. Пока идёт расчёт, каждые 400 мс в лог выводится `report calculation in progress`. После завершения или отмены расчёта тикер останавливается.

Ledger кеширует суммы по категориям на 30 секунд. Ключ включает пользователя, версию отчёта и даты. При `details=true` Ledger отдельно получает бюджеты и рассчитывает проценты с учётом текущих лимитов. Изменение лимита не сбрасывает кеш сумм расходов. См. [проверку кеша](#проверка-кеша).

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

Запускайте команды из корня проекта с Go 1.27.1 и GNU Make.

| Команда | Что запускает |
| --- | --- |
| `make test` | Короткие тесты Auth, Gateway и Ledger без внешних сервисов, с записью покрытия в `cover.out` |
| `make test-integration` | Интеграционные тесты Gateway и все тесты пакета `rediscache` с подробным выводом |
| `make test-all` | Все тесты трёх модулей, включая интеграционные, с записью покрытия в `cover.out` |
| `make test-race` | Короткие тесты трёх модулей с детектором гонок. Нужны CGO и C-компилятор |

Тесты с внешними сервисами пропускаются только в режиме `-short`. При обычном запуске отсутствие обязательной переменной окружения завершает соответствующий тест с ошибкой. Проверить покрытие после `make test` или `make test-all` можно командой `go tool cover '-func=cover.out'`.

### Интеграционные тесты

Тесты создают пользователей, бюджеты и траты. Запустите тестовый стенд и войдите в тестовый аккаунт по инструкции [«Проверить API»](#2-проверить-api). Оставьте терминал открытым. Для тестов кеша запустите отдельный Redis без пароля на порту `16379`.

```sh
docker run -d --rm --name cashcraft-redis-test -p 127.0.0.1:16379:6379 redis:7-alpine
docker exec cashcraft-redis-test redis-cli ping
```

Дождитесь `PONG`. В том же терминале задайте адреса Gateway, Ledger и тестового Redis. В `LEDGER_TEST_TOKEN` передайте JWT без префикса `Bearer`. Если изменили `LEDGER_PORT`, замените `50051` на выбранный порт.

**Linux**

```bash
export GATEWAY_TEST_URL="$base"
export LEDGER_TEST_ADDR="localhost:50051"
export LEDGER_TEST_TOKEN="$TOKEN"
export REDIS_TEST_ADDR="localhost:16379"
make test-integration
```

**Windows**

```
$env:GATEWAY_TEST_URL = $base
$env:LEDGER_TEST_ADDR = "localhost:50051"
$env:LEDGER_TEST_TOKEN = $session.access_token
$env:REDIS_TEST_ADDR = "localhost:16379"
make test-integration
```

Пять тестов используют реальный Redis для проверки отсутствующего ключа, записи и чтения, истечения TTL, повреждённого JSON и отмены контекста. Тест таймаута открывает локальный TCP-порт и имитирует зависший Redis. Он выполняется и в режиме `-short`.

Для полного прогона выполните `make test-all` в том же терминале. После завершения проверок остановите временный контейнер командой `docker stop cashcraft-redis-test`.

### Проверка гонок через Docker

Если локально нет C-компилятора, запустите короткие тесты с детектором гонок в контейнере.

```
docker run --rm -v "${PWD}:/src:ro" -w /src -e CGO_ENABLED=1 golang:1.27.1-alpine sh -c "apk add --no-cache gcc musl-dev && go test -race -short -count=1 ./auth/... ./gateway/... ./ledger/..."
```

### Проверка отдельных пакетов

Для запуска из корня проекта без внешних сервисов используйте `-short`. Для проверки с интеграционными тестами подготовьте окружение, как описано выше, и уберите этот флаг.

```sh
go test -short -v -count=1 -coverprofile=cover-ledger.out ./ledger/...
go tool cover '-func=cover-ledger.out'
go test -short -v -count=1 -coverprofile=cover-gateway.out ./gateway/internal/api
go tool cover '-func=cover-gateway.out'
```

Тест `TestBudgetInvalidationDuringCacheFill` воспроизводит запоздалую запись в кеш на двух экземплярах Ledger с общими тестовыми хранилищами. Первый экземпляр читает старый список, второй обновляет бюджет, затем первый сохраняет старый список под прежней версией. Тест проверяет, что следующий запрос возвращает новый лимит.

```sh
go test ./ledger/internal/service -run '^TestBudgetInvalidationDuringCacheFill$' -count=100
```
