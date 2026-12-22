DATABASE_URL ?= postgres://shop:shop@127.0.0.1:5433/shop?sslmode=disable
TEST_DATABASE_URL ?= postgres://shop:shop@127.0.0.1:5433/shop_test?sslmode=disable
export DATABASE_URL
export TEST_DATABASE_URL

GOOSE = go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -dir internal/infrastructure/postgres/migrations

.PHONY: db backend frontend test reset check swagger migration migrate-up migrate-down migrate-status

db:
	podman compose up -d --wait db

backend:
	cd backend && go run $(GOFLAGS) ./cmd/server

frontend:
	cd frontend && npm install && npm run dev

test: db
	podman compose exec -T db psql -U shop -d shop -tc "SELECT 1 FROM pg_database WHERE datname = 'shop_test'" | grep -q 1 || \
		podman compose exec -T db createdb -U shop shop_test
	cd backend && go test -count=1 $(GOFLAGS) ./...

reset:
	cd backend && go run ./cmd/server -reset

swagger:
	cd backend && go tool swag init -g cmd/server/main.go -o docs --parseInternal

# make migration name=add_something
migration:
	cd backend && $(GOOSE) create $(name) sql

# The backend also applies pending migrations when it starts.
migrate-up:
	cd backend && $(GOOSE) postgres "$(DATABASE_URL)" up

migrate-down:
	cd backend && $(GOOSE) postgres "$(DATABASE_URL)" down

migrate-status:
	cd backend && $(GOOSE) postgres "$(DATABASE_URL)" status

check:
	cd backend && go build ./... && go vet ./...
	cd frontend && npm install && npm run build
