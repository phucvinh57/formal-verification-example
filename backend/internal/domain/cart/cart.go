// Package cart holds what a customer intends to buy.
package cart

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type Item struct {
	ProductID  int64  `json:"productId"`
	Name       string `json:"name"`
	Emoji      string `json:"emoji"`
	PriceCents int64  `json:"priceCents"`
	Quantity   int    `json:"quantity"`
	Available  int    `json:"available"`
}

type Cart struct {
	Items         []Item `json:"items"`
	SubtotalCents int64  `json:"subtotalCents"`
}

func New(items []Item) Cart {
	return Cart{Items: items, SubtotalCents: Subtotal(items)}
}

func Subtotal(items []Item) int64 {
	var sum int64
	for _, it := range items {
		sum += it.PriceCents * int64(it.Quantity)
	}
	return sum
}

func CheckAddition(quantity int) error {
	if quantity <= 0 {
		return shared.Invalid("Add at least one item.")
	}
	return nil
}

// CheckQuantity validates a new quantity for an item. 0 removes it.
func CheckQuantity(quantity int) error {
	if quantity < 0 {
		return shared.Invalid("The quantity can't be negative.")
	}
	return nil
}

type Repository interface {
	List(ctx context.Context, userID int64) ([]Item, error)
	// Lock locks the items for the rest of the transaction and returns them by ascending product ID.
	Lock(ctx context.Context, userID int64) ([]Item, error)
	Add(ctx context.Context, userID, productID int64, quantity int) error
	SetQuantity(ctx context.Context, userID, productID int64, quantity int) error
	Remove(ctx context.Context, userID, productID int64) error
}
