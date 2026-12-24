package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

// The functions below move an order's items through the warehouse. Items are sorted by
// product ID, so every transaction locks products in the same order.

func releaseReserved(ctx context.Context, tx Repositories, items []order.Item) error {
	for _, it := range items {
		if err := tx.Products.AddReserved(ctx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
	}
	return nil
}

func restoreStock(ctx context.Context, tx Repositories, items []order.Item, note string) error {
	for _, it := range items {
		if err := tx.Products.AddStock(ctx, it.ProductID, it.Quantity); err != nil {
			return err
		}
		if err := tx.Products.InsertMovement(ctx, it.ProductID, it.Quantity, note); err != nil {
			return err
		}
	}
	return nil
}

// markPaid moves reserved stock out of the warehouse and marks the order paid.
func markPaid(ctx context.Context, tx Repositories, o order.Order) error {
	for _, it := range o.Items {
		if err := tx.Products.AddReserved(ctx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
		if err := tx.Products.AddStock(ctx, it.ProductID, -it.Quantity); err != nil {
			return err
		}
		if err := tx.Products.InsertMovement(ctx, it.ProductID, -it.Quantity, "Sale"); err != nil {
			return err
		}
	}
	return tx.Orders.SetStatus(ctx, o.ID, order.StatusPaid)
}
