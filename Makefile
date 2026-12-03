.PHONY: db-up db-down run build test test-race test-integration bench test-connect

TEST_PG_PORT ?= 55432
TEST_DATABASE_URL ?= postgres://test:test@localhost:$(TEST_PG_PORT)/test?sslmode=disable

db-up:
	docker compose up -d --wait db

db-down:
	docker compose down

# Local run: config loads .env (localhost), the database runs in Docker.
run: db-up
	go run ./cmd/server

build:
	go build ./...

test:
	go test ./...

test-race:
	go test -race ./...

# Starts a disposable PostgreSQL container, runs integration tests and removes it.
test-integration:
	@name=jarvis-test-db; \
	docker rm -f $$name >/dev/null 2>&1 || true; \
	docker run --rm -d --name $$name \
		-e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test \
		-p $(TEST_PG_PORT):5432 postgres:17-alpine >/dev/null || exit 1; \
	trap 'docker rm -f $$name >/dev/null 2>&1 || true' EXIT; \
	ok=0; \
	for i in $$(seq 1 30); do \
		if docker exec $$name pg_isready -U test -d test >/dev/null 2>&1; then ok=1; break; fi; \
		sleep 1; \
	done; \
	if [ $$ok -ne 1 ]; then echo "postgres did not become ready"; exit 1; fi; \
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test ./tests -run 'TestPostgres|TestRegressionDomainAndSQLCancelFinishAgree' -race -v

bench:
	go test ./tests -run '^$$' -bench=. -benchmem

test-connect:
	go run ./cmd/loadgen -conns 200 -requests 2000 -mode create -keepalive=false
	go run ./cmd/loadgen -url http://localhost:8080 -conns 100 -requests 5000 -mode lifecycle
