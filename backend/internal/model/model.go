// Package model holds the types shared by every layer. Money is in cents.
package model

import "time"

type Status string

const (
	StatusPending   Status = "pending"
	StatusPaid      Status = "paid"
	StatusShipped   Status = "shipped"
	StatusDelivered Status = "delivered"
	StatusCancelled Status = "cancelled"
	StatusExpired   Status = "expired"
	StatusRefunded  Status = "refunded"
)

var Statuses = []Status{
	StatusPending, StatusPaid, StatusShipped, StatusDelivered,
	StatusCancelled, StatusExpired, StatusRefunded,
}

const (
	MethodWallet = "wallet"
	MethodCard   = "card"
)

type User struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	WalletCents int64  `json:"walletCents"`
}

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

type CartItem struct {
	ProductID  int64  `json:"productId"`
	Name       string `json:"name"`
	Emoji      string `json:"emoji"`
	PriceCents int64  `json:"priceCents"`
	Quantity   int    `json:"quantity"`
	Available  int    `json:"available"`
}

type Cart struct {
	Items         []CartItem `json:"items"`
	SubtotalCents int64      `json:"subtotalCents"`
}

type Coupon struct {
	ID               int64
	Code             string
	Kind             string // "percent" or "fixed"
	Value            int64  // percent, or cents
	MinSubtotalCents int64
	MaxUses          int
	ExpiresAt        *time.Time
}

type Quote struct {
	Code          string `json:"code"`
	SubtotalCents int64  `json:"subtotalCents"`
	DiscountCents int64  `json:"discountCents"`
	TotalCents    int64  `json:"totalCents"`
}

type Order struct {
	ID            int64       `json:"id"`
	UserID        int64       `json:"userId"`
	UserName      string      `json:"userName"`
	Status        Status      `json:"status"`
	SubtotalCents int64       `json:"subtotalCents"`
	DiscountCents int64       `json:"discountCents"`
	TotalCents    int64       `json:"totalCents"`
	RefundedCents int64       `json:"refundedCents"`
	CouponCode    string      `json:"couponCode,omitempty"`
	PaymentMethod string      `json:"paymentMethod,omitempty"`
	CreatedAt     time.Time   `json:"createdAt"`
	ExpiresAt     time.Time   `json:"expiresAt"`
	Items         []OrderItem `json:"items,omitempty"`
}

type OrderItem struct {
	ProductID  int64  `json:"productId"`
	Name       string `json:"name"`
	Emoji      string `json:"emoji"`
	PriceCents int64  `json:"priceCents"`
	Quantity   int    `json:"quantity"`
}

type Payment struct {
	ID          int64
	OrderID     int64
	Method      string
	AmountCents int64
	Status      string
	ProviderRef string
}

type StockMovement struct {
	ID        int64     `json:"id"`
	ProductID int64     `json:"productId"`
	Delta     int       `json:"delta"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

type StatusSummary struct {
	Status     Status `json:"status"`
	Orders     int    `json:"orders"`
	TotalCents int64  `json:"totalCents"`
}

type TopProduct struct {
	ProductID int64  `json:"productId"`
	Name      string `json:"name"`
	Emoji     string `json:"emoji"`
	Units     int    `json:"units"`
}

type Dashboard struct {
	Orders       int             `json:"orders"`
	RevenueCents int64           `json:"revenueCents"`
	ByStatus     []StatusSummary `json:"byStatus"`
	TopProducts  []TopProduct    `json:"topProducts"`
	LowStock     []Product       `json:"lowStock"`
}
