package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
)

type CatalogService struct {
	store Store
	repos Repositories
	cache ProductCache
}

type ProductInput struct {
	catalog.Details
	Stock int `json:"stock"` // opening stock, used on creation only
}

func (s *CatalogService) Products(ctx context.Context, f catalog.Filter) ([]catalog.Product, error) {
	return s.repos.Products.List(ctx, f)
}

func (s *CatalogService) Movements(ctx context.Context, productID int64) ([]catalog.StockMovement, error) {
	return s.repos.Products.ListMovements(ctx, productID)
}

func (s *CatalogService) Product(ctx context.Context, id int64) (catalog.Product, error) {
	p, version, ok := s.cache.Get(id)
	if ok {
		return p, nil
	}
	p, err := s.repos.Products.Get(ctx, id)
	if err != nil {
		return p, err
	}
	s.cache.Put(p, version)
	return p, nil
}

func (s *CatalogService) Create(ctx context.Context, in ProductInput) (catalog.Product, error) {
	p, err := catalog.NewProduct(in.Details, in.Stock)
	if err != nil {
		return p, err
	}
	err = s.store.InTx(ctx, func(tx Repositories) error {
		id, err := tx.Products.Insert(ctx, p)
		if err != nil {
			return err
		}
		p.ID = id
		if p.Stock == 0 {
			return nil
		}
		return tx.Products.InsertMovement(ctx, id, p.Stock, "Opening stock")
	})
	p.Available = p.Stock
	return p, err
}

func (s *CatalogService) Update(ctx context.Context, id int64, in ProductInput) (catalog.Product, error) {
	return s.change(ctx, id, func(ctx context.Context, tx Repositories) error {
		p, err := tx.Products.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := p.Revise(in.Details); err != nil {
			return err
		}
		return tx.Products.Save(ctx, p)
	})
}

func (s *CatalogService) Restock(ctx context.Context, id int64, quantity int, note string) (catalog.Product, error) {
	note, err := catalog.RestockNote(quantity, note)
	if err != nil {
		return catalog.Product{}, err
	}
	return s.change(ctx, id, func(ctx context.Context, tx Repositories) error {
		if err := tx.Products.AddStock(ctx, id, quantity); err != nil {
			return err
		}
		return tx.Products.InsertMovement(ctx, id, quantity, note)
	})
}

// change runs fn in a transaction and returns the product as it is afterwards.
func (s *CatalogService) change(ctx context.Context, id int64, fn func(context.Context, Repositories) error) (catalog.Product, error) {
	ctx = context.WithoutCancel(ctx) // the cache has to hear of a committed change
	var p catalog.Product
	err := s.store.InTx(ctx, func(tx Repositories) error {
		if err := fn(ctx, tx); err != nil {
			return err
		}
		var err error
		p, err = tx.Products.Get(ctx, id)
		return err
	})
	if err != nil {
		return catalog.Product{}, err
	}
	s.cache.Invalidate(id)
	return p, nil
}
