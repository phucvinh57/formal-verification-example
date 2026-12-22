package service

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

func subtotal(items []model.CartItem) int64 {
	var sum int64
	for _, it := range items {
		sum += it.PriceCents * int64(it.Quantity)
	}
	return sum
}

func (s *Service) Cart(ctx context.Context, userID int64) (model.Cart, error) {
	items, err := store.ListCart(ctx, s.pool, userID)
	return model.Cart{Items: items, SubtotalCents: subtotal(items)}, err
}

func (s *Service) AddToCart(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error) {
	if quantity <= 0 {
		return model.Cart{}, invalid("Add at least one item.")
	}
	p, err := store.GetProduct(ctx, s.pool, productID)
	if err != nil {
		return model.Cart{}, err
	}
	if !p.Active {
		return model.Cart{}, invalid("%s is no longer for sale.", p.Name)
	}
	if err := store.AddToCart(ctx, s.pool, userID, productID, quantity); err != nil {
		return model.Cart{}, err
	}
	return s.Cart(ctx, userID)
}

func (s *Service) SetCartQuantity(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error) {
	var err error
	if quantity == 0 {
		err = store.RemoveFromCart(ctx, s.pool, userID, productID)
	} else {
		err = store.SetCartQuantity(ctx, s.pool, userID, productID, quantity)
	}
	if err != nil {
		return model.Cart{}, err
	}
	return s.Cart(ctx, userID)
}
