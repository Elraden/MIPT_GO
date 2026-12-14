ifneq ($(filter migrate-up migrate-down,$(MAKECMDGOALS)),)
-include .env
endif

DATABASE_URL ?= postgres://postgres:postgres@localhost:5434/cashapp?sslmode=disable
MIGRATE_DB ?= compose
PROTO = proto/ledger/v1/ledger.proto
GOOSE = goose -dir ledger/migrations postgres "$(DATABASE_URL)"
TEST_PACKAGES = ./auth/... ./gateway/... ./ledger/...

ifeq ($(OS),Windows_NT)
EXE = .exe
PROTO_INCLUDE ?= $(shell powershell -NoProfile -Command "Resolve-Path -Relative (Join-Path $$env:LOCALAPPDATA 'Microsoft/WinGet/Packages/Google.Protobuf_*/include') -ErrorAction SilentlyContinue")
endif

.PHONY: build test test-integration test-all test-race migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -o bin/auth$(EXE) ./auth
	go build -o bin/gateway$(EXE) ./gateway
	go build -o bin/ledger$(EXE) ./ledger/cmd/ledger

test:
	go test -short -count=1 -coverprofile=cover.out $(TEST_PACKAGES)

test-integration:
	go test -v -count=1 -run "Integration$$" ./gateway/internal/api
	go test -v -count=1 ./ledger/internal/cache/rediscache

test-all:
	go test -count=1 -coverprofile=cover.out $(TEST_PACKAGES)

test-race:
	go test -race -short -count=1 $(TEST_PACKAGES)

migrate-up:
ifeq ($(MIGRATE_DB),compose)
	docker compose up -d --wait db
endif
	@$(GOOSE) up

migrate-down:
	@$(GOOSE) down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose --profile public down

logs:
	docker compose logs -f gateway ledger auth db

PROTO_PATH = -I ./proto $(if $(PROTO_INCLUDE),-I "$(PROTO_INCLUDE)")
proto:
	protoc $(PROTO_PATH) --go_out=./auth --go_opt=paths=source_relative --go-grpc_out=./auth --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
	protoc $(PROTO_PATH) --go_out=./ledger --go_opt=paths=source_relative --go-grpc_out=./ledger --go-grpc_opt=paths=source_relative $(PROTO)
	protoc $(PROTO_PATH) --go_out=./gateway --go_opt=paths=source_relative --go-grpc_out=./gateway --go-grpc_opt=paths=source_relative $(PROTO)
