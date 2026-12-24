package httpapi

import (
	"errors"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/cart"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
)

// The tags repeat rules the domain also checks, so both must agree.
func TestTagsMatchDomain(t *testing.T) {
	v := newInputValidator()
	check := func(input any, domain error) {
		t.Helper()
		got, want := "", ""
		var he *echo.HTTPError
		if err := v.Validate(input); errors.As(err, &he) {
			got = he.Message
		} else if err != nil {
			t.Fatalf("%+v: %v", input, err)
		}
		if domain != nil {
			want = domain.Error()
		}
		if got != want {
			t.Errorf("%+v: tags say %q, domain says %q", input, got, want)
		}
	}
	for _, n := range []int{-1, 0, 1, 100000, 100001} {
		check(&topUpInput{AmountCents: int64(n)}, customer.CheckTopUp(int64(n)))
		check(&addToCartInput{Quantity: n}, cart.CheckAddition(n))
		check(&quantityInput{Quantity: n}, cart.CheckQuantity(n))
		check(&refundInput{AmountCents: int64(n)}, order.CheckRefundAmount(int64(n)))
		_, err := catalog.RestockNote(n, "")
		check(&restockInput{Quantity: n}, err)
	}
	for _, s := range append(order.Statuses, "", "Shipped", "shipped delivered") {
		check(&statusInput{Status: s}, order.CheckFulfilmentTarget(s))
	}
}
