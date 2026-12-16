SERVICE_NAME ?= kasora
PACKAGE_NAME ?= kasora

.PHONY: init-module start reset rebuild-app rebuild-debug-app docker-build docker-run \
	migrate-up migrate-down migration-new seed test test-integration dev-run \
	generate-mock lint test-and-lint

# ---------- Setup ----------
# Creates go.mod/go.sum with versions pinned for go 1.25 (run once)
init-module:
	./scripts/init-module.sh $(MODULE)

# ---------- Local stack ----------
start:
	docker compose up -d --no-deps

reset:
	docker compose up -d --no-deps --build app migrations

rebuild-app:
	docker compose stop app-debug
	docker compose up -d --no-deps --build app

rebuild-debug-app:
	docker compose stop app
	docker compose up -d --no-deps --build app-debug

# ---------- Codegen ----------
generate-mock:
	mockgen -source=./internal/handler/http/common.go -package=_mock -destination=./internal/_mock/usecase_mock.go
	mockgen -source=./internal/usecase/common.go -package=_mock -destination=./internal/_mock/repository_mock.go

# ---------- Docker ----------
docker-build:
	docker build \
		-t $(SERVICE_NAME) \
		-f deployment/Dockerfile .

docker-run:
	docker run -d --rm -p 8000:8000 $(SERVICE_NAME)

# ---------- Database (dbmate) ----------
migrate-up:
	@if [ -z "$$DATABASE_URL" ]; then echo "Error: DATABASE_URL is not set."; exit 1; fi
	dbmate --no-dump-schema -d migration/db/script -u $$DATABASE_URL up

migrate-down:
	@if [ -z "$$DATABASE_URL" ]; then echo "Error: DATABASE_URL is not set."; exit 1; fi
	dbmate --no-dump-schema -d migration/db/script -u $$DATABASE_URL down

migration-new:
	@if [ -z "$(name)" ]; then echo "Usage: make migration-new name=your_migration_name"; exit 1; fi
	dbmate --no-dump-schema -d migration/db/script new $(name)

seed:
	@if [ -z "$$DATABASE_URL" ]; then echo "Error: DATABASE_URL is not set."; exit 1; fi
	for f in migration/db/seed/*.sql; do psql $$DATABASE_URL < $$f; done

# ---------- Dev ----------
dev-run:
	go run main.go

test:
	go test ./...

test-integration:
	go test -v -tags integration ./integration-test/...

lint:
	golangci-lint run ./...
	gosec ./internal/... ./util/... ./init/...

test-and-lint: test lint
