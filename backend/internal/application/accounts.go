package application

import (
	"context"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
)

type AccountService struct {
	repos Repositories
}

func (s *AccountService) Users(ctx context.Context) ([]customer.User, error) {
	return s.repos.Customers.List(ctx)
}

func (s *AccountService) User(ctx context.Context, id int64) (customer.User, error) {
	return s.repos.Customers.Get(ctx, id)
}

func (s *AccountService) TopUp(ctx context.Context, userID, cents int64) (customer.User, error) {
	if err := customer.CheckTopUp(cents); err != nil {
		return customer.User{}, err
	}
	if err := s.repos.Customers.CreditWallet(ctx, userID, cents); err != nil {
		return customer.User{}, err
	}
	return s.repos.Customers.Get(ctx, userID)
}
