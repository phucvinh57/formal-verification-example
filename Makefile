DATABASE_URL ?= postgres://shop:shop@127.0.0.1:5433/shop?sslmode=disable
TEST_DATABASE_URL ?= postgres://shop:shop@127.0.0.1:5433/shop_test?sslmode=disable
export DATABASE_URL
export TEST_DATABASE_URL

.PHONY: db backend frontend test reset check

db:
	docker compose up -d --wait db

backend:
	cd backend && go run $(GOFLAGS) ./cmd/server

frontend:
	cd frontend && npm install && npm run dev

test: db
	docker compose exec -T db psql -U shop -d shop -tc "SELECT 1 FROM pg_database WHERE datname = 'shop_test'" | grep -q 1 || \
		docker compose exec -T db createdb -U shop shop_test
	cd backend && go test -count=1 $(GOFLAGS) ./...

reset:
	cd backend && go run ./cmd/server -reset

check:
	cd backend && go build ./... && go vet ./...
	cd frontend && npm install && npm run build
