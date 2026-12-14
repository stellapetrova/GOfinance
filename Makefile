include .env
export

.PHONY: proto build test compose-up compose-down logs migrate-up migrate-down

proto:
	protoc -I ./proto \
		--go_out=./ledger --go_opt=paths=source_relative \
		--go-grpc_out=./ledger --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto
	protoc -I ./proto \
		--go_out=./gateway --go_opt=paths=source_relative \
		--go-grpc_out=./gateway --go-grpc_opt=paths=source_relative \
		proto/ledger/v1/ledger.proto

build:
	cd gateway && go build -o ../bin/gateway ./cmd/gateway
	cd ledger && go build -o ../bin/ledger ./cmd/ledger

test:
	cd gateway && go test ./... -cover
	cd ledger && go test ./... -cover -coverprofile=../../cover.out

compose-up:
	docker compose up -d

compose-down:
	docker compose down -v

logs:
	docker compose logs -f gateway ledger db

migrate-up:
	goose -dir ./ledger/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir ./ledger/migrations postgres "$(DATABASE_URL)" down