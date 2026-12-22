package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
)

type carts struct{ db db }
type coupons struct{ db db }
type customers struct{ db db }
type orders struct{ db db }
type payments struct{ db db }
type products struct{ db db }
type reports struct{ db db }

func repositories(q db) application.Repositories {
	return application.Repositories{
		Products:  products{q},
		Carts:     carts{q},
		Coupons:   coupons{q},
		Orders:    orders{q},
		Payments:  payments{q},
		Customers: customers{q},
	}
}

// Store implements application.Store.
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) Store { return Store{pool: pool} }

func (s Store) Repositories() application.Repositories { return repositories(s.pool) }

func (s Store) InTx(ctx context.Context, fn func(tx application.Repositories) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(repositories(tx)) })
}

// Reports implements application.ReportQueries.
func (s Store) Reports() application.ReportQueries { return reports{s.pool} }
