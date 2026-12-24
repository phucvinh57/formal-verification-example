package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type CartService struct {
	store Store
	repos Repositories
}

func (s *CartService) Cart(ctx context.Context, userID int64) (cart.Cart, error) {
	items, err := s.repos.Carts.List(ctx, userID)
	return cart.New(items), err
}

func (s *CartService) Add(ctx context.Context, userID, productID int64, quantity int) (cart.Cart, error) {
	if err := cart.CheckAddition(quantity); err != nil {
		return cart.Cart{}, err
	}
	p, err := s.repos.Products.Get(ctx, productID)
	if err != nil {
		return cart.Cart{}, err
	}
	if !p.Active {
		return cart.Cart{}, shared.Invalid("%s is no longer for sale.", p.Name)
	}
	if err := s.repos.Carts.Add(ctx, userID, productID, quantity); err != nil {
		return cart.Cart{}, err
	}
	return s.Cart(ctx, userID)
}

// RemoveOne takes one unit out of the cart, however many there are by now.
func (s *CartService) RemoveOne(ctx context.Context, userID, productID int64) (cart.Cart, error) {
	err := s.store.InTx(ctx, func(tx Repositories) error {
		items, err := tx.Carts.Lock(ctx, userID)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.ProductID != productID {
				continue
			}
			if it.Quantity == 1 {
				return tx.Carts.Remove(ctx, userID, productID)
			}
			return tx.Carts.SetQuantity(ctx, userID, productID, it.Quantity-1)
		}
		return nil // it has left the cart meanwhile
	})
	if err != nil {
		return cart.Cart{}, err
	}
	return s.Cart(ctx, userID)
}

func (s *CartService) SetQuantity(ctx context.Context, userID, productID int64, quantity int) (cart.Cart, error) {
	err := cart.CheckQuantity(quantity)
	if err != nil {
		return cart.Cart{}, err
	}
	if quantity == 0 {
		err = s.repos.Carts.Remove(ctx, userID, productID)
	} else {
		err = s.repos.Carts.SetQuantity(ctx, userID, productID, quantity)
	}
	if err != nil {
		return cart.Cart{}, err
	}
	return s.Cart(ctx, userID)
}
