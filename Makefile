.PHONY: setup-hooks up down dev-backend dev-frontend build-backend build-frontend lint lint-fix test

setup-hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit

up:
	docker compose up -d

down:
	docker compose down

dev-backend:
	cd backend && go run ./cmd/server

dev-frontend:
	cd frontend && npm run dev

build-backend:
	cd backend && go build -o bin/server ./cmd/server

build-frontend:
	cd frontend && npm run build

lint:
	cd backend && (command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || go vet ./...)
	cd frontend && npm run lint && npm run typecheck

lint-fix:
	cd backend && gofmt -w . && (command -v golangci-lint >/dev/null 2>&1 && golangci-lint run --fix ./... || go vet ./...)
	cd frontend && npm run lint:fix

test:
	cd backend && go test -race -cover ./...
	cd frontend && npm test
