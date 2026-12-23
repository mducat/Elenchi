# Elenchi — common tasks. Requires Go 1.24+, Node 20+, Docker (for the database).
DATABASE_URL ?= postgres://elenchi:elenchi@localhost:5432/elenchi?sslmode=disable
export DATABASE_URL

.PHONY: setup db migrate api worker web generate test check demo up down

setup:            ## Resolve Go modules and install frontend deps
	cd backend && go mod tidy
	cd frontend && npm install
	@test -f .env || cp .env.example .env

db:               ## Start only PostgreSQL (+AGE, +pgvector)
	docker compose up -d db

migrate:          ## Apply SQL migrations
	cd backend && go run ./cmd/migrate

api:              ## Run the API on :8080
	cd backend && go run ./cmd/api

worker:           ## Run the job worker (extraction + evaluation)
	cd backend && go run ./cmd/worker

web:              ## Run the SvelteKit dev server on :5173
	cd frontend && npm run dev

generate:         ## Regenerate sqlc queries, OpenAPI server and TS types
	cd backend && sqlc generate && oapi-codegen -config oapi-codegen.yaml ../api/openapi.yaml
	cd frontend && npm run gen:api

test:             ## Go unit tests (engines, extraction contract, text analysis)
	cd backend && go vet ./... && go test ./...
	cd analysis && go vet ./... && go test ./...

check:            ## Frontend type-check
	cd frontend && npm run check

demo:             ## Run the Swedish carbon-tax journey against a running API
	python3 scripts/demo_swedish.py http://localhost:8080

up:               ## Full stack in Docker (db, migrate, api, worker)
	docker compose up --build

down:
	docker compose down
