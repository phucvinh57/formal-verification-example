// Package catalog holds the products on sale and their stock.
package catalog

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

type Product struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Emoji       string `json:"emoji"`
	PriceCents  int64  `json:"priceCents"`
	Stock       int    `json:"stock"`
	Reserved    int    `json:"reserved"`
	Available   int    `json:"available"`
	Active      bool   `json:"active"`
}

// Details are the editable parts of a product. A nil field is left unchanged.
type Details struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Category    *string `json:"category"`
	Emoji       *string `json:"emoji"`
	PriceCents  *int64  `json:"priceCents"`
	Active      *bool   `json:"active"`
}

type StockMovement struct {
	ID        int64     `json:"id"`
	ProductID int64     `json:"productId"`
	Delta     int       `json:"delta"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

// NewProduct builds a product that isn't stored yet.
func NewProduct(d Details, openingStock int) (Product, error) {
	p := Product{Emoji: "📦", Active: true, Stock: openingStock}
	if err := p.Revise(d); err != nil {
		return p, err
	}
	if p.Stock < 0 {
		return p, shared.Invalid("Opening stock can't be negative.")
	}
	return p, nil
}

// Revise applies new details and checks that the product is still valid.
func (p *Product) Revise(d Details) error {
	if d.Name != nil {
		p.Name = strings.TrimSpace(*d.Name)
	}
	if d.Description != nil {
		p.Description = strings.TrimSpace(*d.Description)
	}
	if d.Category != nil {
		p.Category = strings.TrimSpace(*d.Category)
	}
	if d.Emoji != nil {
		p.Emoji = strings.TrimSpace(*d.Emoji)
	}
	if d.PriceCents != nil {
		p.PriceCents = *d.PriceCents
	}
	if d.Active != nil {
		p.Active = *d.Active
	}
	if p.Name == "" || p.Category == "" {
		return shared.Invalid("A product needs a name and a category.")
	}
	if p.PriceCents <= 0 {
		return shared.Invalid("The price must be more than zero.")
	}
	return nil
}

// CheckSellable reports whether this many units can be ordered now.
func (p Product) CheckSellable(quantity int) error {
	if !p.Active {
		return shared.Conflict("%s is no longer for sale.", p.Name)
	}
	if p.Available < quantity {
		return shared.Conflict("Only %d of %s left.", max(p.Available, 0), p.Name)
	}
	return nil
}

const maxNoteLength = 60

// RestockNote validates a restock and returns the note to record with it.
func RestockNote(quantity int, note string) (string, error) {
	if quantity <= 0 {
		return "", shared.Invalid("Restock at least one unit.")
	}
	if note == "" {
		note = "Restock"
	}
	if utf8.RuneCountInString(note) > maxNoteLength {
		return "", shared.Invalid("Keep the note to %d characters.", maxNoteLength)
	}
	return note, nil
}
