package catalog

import "context"

type Filter struct {
	Search          string
	Category        string
	IncludeInactive bool
}

type Repository interface {
	List(ctx context.Context, f Filter) ([]Product, error)
	ListLowStock(ctx context.Context, below int) ([]Product, error)
	Get(ctx context.Context, id int64) (Product, error)
	Insert(ctx context.Context, p Product) (int64, error)
	Save(ctx context.Context, p Product) error
	AddStock(ctx context.Context, productID int64, delta int) error
	AddReserved(ctx context.Context, productID int64, delta int) error
	InsertMovement(ctx context.Context, productID int64, delta int, note string) error
	ListMovements(ctx context.Context, productID int64) ([]StockMovement, error)
}
