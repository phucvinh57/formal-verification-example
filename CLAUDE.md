# CLAUDE.md

Corner Shop: a Go + React + PostgreSQL shop with concurrency, logic and state-consistency bugs planted on purpose, used as a target for formal verification.

## Verification work ignores SPOILERS.md

`SPOILERS.md` is the answer key. When finding, modelling, verifying or fixing bugs:

- Don't open, search or quote it. Exclude it from repo-wide searches (`git grep <pattern> -- ':!SPOILERS.md'`).
- Tell any subagent the same.
- Derive properties from "How the shop should behave" in [README.md](README.md), and findings from the code.

## Commands

| Command | Purpose |
|---|---|
| `make db` | Start PostgreSQL (`podman compose`, port 5433) |
| `make backend` | API on 127.0.0.1:8080, Swagger UI at `/swagger/index.html` |
| `make frontend` | Vite on 127.0.0.1:5173, proxies `/api` |
| `make test` | Backend tests on the `shop_test` database (`GOFLAGS=-race` for the race detector) |
| `make check` | Go build and vet, frontend type-check and build |
| `make swagger` | Regenerate `backend/docs` after changing handler comments |
| `make reset` | Restore demo data (stop the backend first) |
| `make migration name=...` | New migration |

A single test: `cd backend && TEST_DATABASE_URL=postgres://shop:shop@127.0.0.1:5433/shop_test?sslmode=disable go test -run <Name> ./...` (needs `make test` to have created the database once). Without `TEST_DATABASE_URL` the API tests are skipped, not failed.

## Layout

- `backend/internal/domain`: business rules and repository interfaces, one package per context
- `backend/internal/application`: use cases, transaction boundaries (`Store.InTx`), reports
- `backend/internal/infrastructure`: postgres, fake card provider, product cache, events, config
- `backend/internal/interfaces`: HTTP handlers ([Echo](https://echo.labstack.com) v5) and the order-expiry worker
- `src`: React frontend

`Store.Repositories()` commits each call on its own; only `Store.InTx` groups calls into one transaction.

[Quint](https://quint-lang.org) is installed as a dev dependency (`bunx quint`) for writing specs.
