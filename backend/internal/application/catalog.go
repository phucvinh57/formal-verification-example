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
	if p, ok := s.cache.Get(id); ok {
		return p, nil
	}
	p, err := s.repos.Products.Get(ctx, id)
	if err != nil {
		return p, err
	}
	s.cache.Put(p)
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
	p, err := s.repos.Products.Get(ctx, id)
	if err != nil {
		return p, err
	}
	if err := p.Revise(in.Details); err != nil {
		return p, err
	}
	if err := s.repos.Products.Save(ctx, p); err != nil {
		return p, err
	}
	s.cache.Invalidate(id)
	return p, nil
}

func (s *CatalogService) Restock(ctx context.Context, id int64, quantity int, note string) (catalog.Product, error) {
	note, err := catalog.RestockNote(quantity, note)
	if err != nil {
		return catalog.Product{}, err
	}
	if err := s.repos.Products.AddStock(ctx, id, quantity); err != nil {
		return catalog.Product{}, err
	}
	s.cache.Invalidate(id)
	if err := s.repos.Products.InsertMovement(ctx, id, quantity, note); err != nil {
		return catalog.Product{}, err
	}
	return s.repos.Products.Get(ctx, id)
}
