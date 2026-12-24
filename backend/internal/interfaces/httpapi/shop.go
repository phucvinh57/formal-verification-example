package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
)

// listUsers godoc
//
//	@Summary	List demo users
//	@Tags		users
//	@Produce	json
//	@Success	200	{array}	customer.User
//	@Failure	500	{object}	errorResponse
//	@Router		/users [get]
func (a *API) listUsers(c *echo.Context) error {
	users, err := a.svc.Accounts.Users(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, users)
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
func (a *API) listProducts(c *echo.Context) error {
	products, err := a.svc.Catalog.Products(c.Request().Context(), catalog.Filter{
		Search: c.QueryParam("q"), Category: c.QueryParam("category"),
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, products)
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
func (a *API) getProduct(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	product, err := a.svc.Catalog.Product(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, product)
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
func (a *API) me(c *echo.Context) error {
	return c.JSON(http.StatusOK, currentUser(c))
}

type topUpInput struct {
	AmountCents int64 `json:"amountCents" validate:"min=1,max=100000" message:"Add between $0.01 and $1,000."`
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
func (a *API) topUp(c *echo.Context) error {
	var in topUpInput
	if err := decode(c, &in); err != nil {
		return err
	}
	user, err := a.svc.Accounts.TopUp(c.Request().Context(), currentUser(c).ID, in.AmountCents)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, user)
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
func (a *API) getCart(c *echo.Context) error {
	cart, err := a.svc.Cart.Cart(c.Request().Context(), currentUser(c).ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cart)
}

type addToCartInput struct {
	ProductID int64 `json:"productId"`
	Quantity  int   `json:"quantity" validate:"min=1" message:"Add at least one item."`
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
func (a *API) addToCart(c *echo.Context) error {
	var in addToCartInput
	if err := decode(c, &in); err != nil {
		return err
	}
	cart, err := a.svc.Cart.Add(c.Request().Context(), currentUser(c).ID, in.ProductID, in.Quantity)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cart)
}

type quantityInput struct {
	Quantity int `json:"quantity" validate:"min=0" message:"The quantity can't be negative."`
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
func (a *API) setCartQuantity(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in quantityInput
	if err := decode(c, &in); err != nil {
		return err
	}
	cart, err := a.svc.Cart.SetQuantity(c.Request().Context(), currentUser(c).ID, id, in.Quantity)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cart)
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
func (a *API) removeFromCart(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	cart, err := a.svc.Cart.SetQuantity(c.Request().Context(), currentUser(c).ID, id, 0)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cart)
}

// removeOneFromCart godoc
//
//	@Summary	Remove one unit of a cart item
//	@Tags		cart
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Success	200	{object}	cart.Cart
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/cart/items/{id}/remove-one [post]
func (a *API) removeOneFromCart(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	cart, err := a.svc.Cart.RemoveOne(c.Request().Context(), currentUser(c).ID, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, cart)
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
func (a *API) quote(c *echo.Context) error {
	var in checkoutInput
	if err := decode(c, &in); err != nil {
		return err
	}
	quote, err := a.svc.Checkout.Quote(c.Request().Context(), currentUser(c).ID, in.Coupon)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, quote)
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
func (a *API) checkout(c *echo.Context) error {
	var in checkoutInput
	if err := decode(c, &in); err != nil {
		return err
	}
	order, err := a.svc.Checkout.Checkout(c.Request().Context(), currentUser(c).ID, in.Coupon, c.Request().Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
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
func (a *API) listOrders(c *echo.Context) error {
	orders, err := a.svc.Orders.Orders(c.Request().Context(), currentUser(c).ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, orders)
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
func (a *API) getOrder(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	order, err := a.svc.Orders.Order(c.Request().Context(), currentUser(c).ID, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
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
func (a *API) pay(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in payInput
	if err := decode(c, &in); err != nil {
		return err
	}
	order, err := a.svc.Payments.Pay(c.Request().Context(), currentUser(c).ID, id, in.Method)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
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
func (a *API) cancel(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	order, err := a.svc.Orders.Cancel(c.Request().Context(), currentUser(c).ID, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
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
func (a *API) orderEvents(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := a.svc.Orders.Order(ctx, currentUser(c).ID, id); err != nil {
		return err
	}

	ch := a.hub.Subscribe(id)
	defer a.hub.Unsubscribe(id, ch)

	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)
	// The browser reloads the order when the stream opens. A comment goes out with the
	// headers, because proxies may hold those back until the body starts.
	if _, err := fmt.Fprint(w, ": open\n\n"); err != nil {
		return err
	}
	if err := rc.Flush(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev := <-ch:
			data, err := json.Marshal(ev)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return err
			}
			if err := rc.Flush(); err != nil {
				return err
			}
		}
	}
}
