// Package customer holds the shop's users and their wallets.
package customer

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
)

const roleAdmin = "admin"

type User struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	WalletCents int64  `json:"walletCents"`
}

func (u User) IsAdmin() bool { return u.Role == roleAdmin }

// Debit takes money from the wallet.
func (u *User) Debit(cents int64) error {
	if u.WalletCents < cents {
		return shared.Conflict("Your wallet balance is too low.")
	}
	u.WalletCents -= cents
	return nil
}

func CheckTopUp(cents int64) error {
	if cents <= 0 || cents > 100000 {
		return shared.Invalid("Add between $0.01 and $1,000.")
	}
	return nil
}

type Repository interface {
	List(ctx context.Context) ([]User, error)
	Get(ctx context.Context, id int64) (User, error)
	// Lock is Get, but also locks the user for the rest of the transaction.
	Lock(ctx context.Context, id int64) (User, error)
	// SetWallet needs the lock, or it overwrites changes made since the user was read.
	SetWallet(ctx context.Context, userID, cents int64) error
	CreditWallet(ctx context.Context, userID, cents int64) error
}
