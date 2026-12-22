package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
)

// listUsers godoc
//
//	@Summary	List demo users
//	@Tags		users
//	@Produce	json
//	@Success	200	{array}	customer.User
//	@Failure	500	{object}	errorResponse
//	@Router		/users [get]
func (a *API) listUsers(r *http.Request) (any, error) {
	return a.svc.Accounts.Users(r.Context())
}

// listProducts godoc
//
//	@Summary	List active products
//	@Tags		products
//	@Produce	json
//	@Param		q	query	string	false	"Search text"
//	@Param		category	query	string	false	"Category"
//	@Success	200	{array}	catalog.Product
//	@Failure	500	{object}	errorResponse
//	@Router		/products [get]
func (a *API) listProducts(r *http.Request) (any, error) {
	q := r.URL.Query()
	return a.svc.Catalog.Products(r.Context(), catalog.Filter{
		Search: q.Get("q"), Category: q.Get("category"),
	})
}

// getProduct godoc
//
//	@Summary	Get a product
//	@Tags		products
//	@Produce	json
//	@Param		id	path	int	true	"Product ID"
//	@Success	200	{object}	catalog.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/products/{id} [get]
func (a *API) getProduct(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Catalog.Product(r.Context(), id)
}

// me godoc
//
//	@Summary	Current user
//	@Tags		users
//	@Produce	json
//	@Security	UserID
//	@Success	200	{object}	customer.User
//	@Failure	401	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/me [get]
func (a *API) me(_ *http.Request, u customer.User) (any, error) { return u, nil }

type topUpInput struct {
	AmountCents int64 `json:"amountCents"`
}

// topUp godoc
//
//	@Summary	Add money to the wallet
//	@Tags		users
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	topUpInput	true	"Request body"
//	@Success	200	{object}	customer.User
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/wallet/topup [post]
func (a *API) topUp(r *http.Request, u customer.User) (any, error) {
	var in topUpInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Accounts.TopUp(r.Context(), u.ID, in.AmountCents)
}

// getCart godoc
//
//	@Summary	Get the cart
//	@Tags		cart
//	@Produce	json
//	@Security	UserID
//	@Success	200	{object}	cart.Cart
//	@Failure	401	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/cart [get]
func (a *API) getCart(r *http.Request, u customer.User) (any, error) {
	return a.svc.Cart.Cart(r.Context(), u.ID)
}

type addToCartInput struct {
	ProductID int64 `json:"productId"`
	Quantity  int   `json:"quantity"`
}

// addToCart godoc
//
//	@Summary	Add an item to the cart
//	@Tags		cart
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	addToCartInput	true	"Request body"
//	@Success	200	{object}	cart.Cart
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/cart/items [post]
func (a *API) addToCart(r *http.Request, u customer.User) (any, error) {
	var in addToCartInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Cart.Add(r.Context(), u.ID, in.ProductID, in.Quantity)
}

type quantityInput struct {
	Quantity int `json:"quantity"`
}

// setCartQuantity godoc
//
//	@Summary	Set the quantity of a cart item (0 removes it)
//	@Tags		cart
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Param		body	body	quantityInput	true	"Request body"
//	@Success	200	{object}	cart.Cart
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/cart/items/{id} [patch]
func (a *API) setCartQuantity(r *http.Request, u customer.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in quantityInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Cart.SetQuantity(r.Context(), u.ID, id, in.Quantity)
}

// removeFromCart godoc
//
//	@Summary	Remove a cart item
//	@Tags		cart
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Success	200	{object}	cart.Cart
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/cart/items/{id} [delete]
func (a *API) removeFromCart(r *http.Request, u customer.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Cart.SetQuantity(r.Context(), u.ID, id, 0)
}

type checkoutInput struct {
	Coupon string `json:"coupon"`
}

// quote godoc
//
//	@Summary	Price the cart with a coupon
//	@Tags		checkout
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	checkoutInput	true	"Request body"
//	@Success	200	{object}	order.Quote
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/checkout/quote [post]
func (a *API) quote(r *http.Request, u customer.User) (any, error) {
	var in checkoutInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Checkout.Quote(r.Context(), u.ID, in.Coupon)
}

// checkout godoc
//
//	@Summary	Place an order
//	@Tags		checkout
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		Idempotency-Key	header	string	false	"Requests with the same key return the same order"
//	@Param		body	body	checkoutInput	true	"Request body"
//	@Success	200	{object}	order.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/checkout [post]
func (a *API) checkout(r *http.Request, u customer.User) (any, error) {
	var in checkoutInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Checkout.Checkout(r.Context(), u.ID, in.Coupon, r.Header.Get("Idempotency-Key"))
}

// listOrders godoc
//
//	@Summary	List my orders
//	@Tags		orders
//	@Produce	json
//	@Security	UserID
//	@Success	200	{array}	order.Order
//	@Failure	401	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/orders [get]
func (a *API) listOrders(r *http.Request, u customer.User) (any, error) {
	return a.svc.Orders.Orders(r.Context(), u.ID)
}

// getOrder godoc
//
//	@Summary	Get an order
//	@Tags		orders
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Success	200	{object}	order.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/orders/{id} [get]
func (a *API) getOrder(r *http.Request, u customer.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Orders.Order(r.Context(), u.ID, id)
}

type payInput struct {
	Method string `json:"method"`
}

// pay godoc
//
//	@Summary	Pay an order
//	@Tags		orders
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Param		body	body	payInput	true	"Request body"
//	@Success	200	{object}	order.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	402	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/orders/{id}/pay [post]
func (a *API) pay(r *http.Request, u customer.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in payInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Payments.Pay(r.Context(), u.ID, id, in.Method)
}

// cancel godoc
//
//	@Summary	Cancel an order
//	@Tags		orders
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Success	200	{object}	order.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/orders/{id}/cancel [post]
func (a *API) cancel(r *http.Request, u customer.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Orders.Cancel(r.Context(), u.ID, id)
}

// orderEvents streams status changes of one order as server-sent events.
//
//	@Summary	Stream status changes of an order (server-sent events)
//	@Tags		orders
//	@Produce	text/event-stream
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Param		user	query	int	false	"User ID, for EventSource which cannot set headers"
//	@Success	200	{object}	order.StatusChanged
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/orders/{id}/events [get]
func (a *API) orderEvents(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	u, err := a.currentUser(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if _, err := a.svc.Orders.Order(r.Context(), u.ID, id); err != nil {
		writeError(w, r, err)
		return
	}

	ch := a.hub.Subscribe(id)
	defer a.hub.Unsubscribe(id, ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)
	if err := rc.Flush(); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			data, err := json.Marshal(ev)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}
