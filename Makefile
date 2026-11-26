.PHONY: db-up db-down run build test test-race

db-up:
	docker compose up -d --wait db

db-down:
	docker compose down

# Локальный запуск: config сама подгружает .env (localhost),
# db поднимается в контейнере.
run: db-up
	go run ./cmd/server

build:
	go build ./...

test:
	go test ./...

test-race:
	go test -race ./...

test-connect:
	go run ./cmd/loadgen -conns 200 -requests 2000 -mode create -keepalive=false
	go run ./cmd/loadgen -url http://localhost:8080 -conns 100 -requests 5000 -mode lifecycle