package service

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

func (s *Service) Product(ctx context.Context, id int64) (model.Product, error) {
	if p, ok := s.products.Get(id); ok {
		return p, nil
	}
	p, err := store.GetProduct(ctx, s.pool, id)
	if err != nil {
		return p, err
	}
	s.products.Put(p)
	return p, nil
}

type ProductInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Category    *string `json:"category"`
	Emoji       *string `json:"emoji"`
	PriceCents  *int64  `json:"priceCents"`
	Active      *bool   `json:"active"`
	Stock       int     `json:"stock"` // opening stock, used on creation only
}

func (in ProductInput) apply(p *model.Product) error {
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		p.Description = strings.TrimSpace(*in.Description)
	}
	if in.Category != nil {
		p.Category = strings.TrimSpace(*in.Category)
	}
	if in.Emoji != nil {
		p.Emoji = strings.TrimSpace(*in.Emoji)
	}
	if in.PriceCents != nil {
		p.PriceCents = *in.PriceCents
	}
	if in.Active != nil {
		p.Active = *in.Active
	}
	if p.Name == "" || p.Category == "" {
		return invalid("A product needs a name and a category.")
	}
	if p.PriceCents <= 0 {
		return invalid("The price must be more than zero.")
	}
	return nil
}

func (s *Service) CreateProduct(ctx context.Context, in ProductInput) (model.Product, error) {
	p := model.Product{Emoji: "📦", Active: true, Stock: in.Stock}
	if err := in.apply(&p); err != nil {
		return p, err
	}
	if p.Stock < 0 {
		return p, invalid("Opening stock can't be negative.")
	}
	err := store.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := store.InsertProduct(ctx, tx, p)
		if err != nil {
			return err
		}
		p.ID = id
		if p.Stock == 0 {
			return nil
		}
		return store.InsertMovement(ctx, tx, id, p.Stock, "Opening stock")
	})
	p.Available = p.Stock
	return p, err
}

func (s *Service) UpdateProduct(ctx context.Context, id int64, in ProductInput) (model.Product, error) {
	p, err := store.GetProduct(ctx, s.pool, id)
	if err != nil {
		return p, err
	}
	if err := in.apply(&p); err != nil {
		return p, err
	}
	if err := store.SaveProduct(ctx, s.pool, p); err != nil {
		return p, err
	}
	s.products.Invalidate(id)
	return p, nil
}

func (s *Service) Restock(ctx context.Context, id int64, quantity int, note string) (model.Product, error) {
	if quantity <= 0 {
		return model.Product{}, invalid("Restock at least one unit.")
	}
	if note == "" {
		note = "Restock"
	}
	if err := store.AddStock(ctx, s.pool, id, quantity); err != nil {
		return model.Product{}, err
	}
	s.products.Invalidate(id)
	if err := store.InsertMovement(ctx, s.pool, id, quantity, note); err != nil {
		return model.Product{}, err
	}
	return store.GetProduct(ctx, s.pool, id)
}
