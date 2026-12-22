package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

func (a *API) listUsers(r *http.Request) (any, error) {
	return store.ListUsers(r.Context(), a.pool)
}

func (a *API) listProducts(r *http.Request) (any, error) {
	q := r.URL.Query()
	return store.ListProducts(r.Context(), a.pool, store.ProductFilter{
		Search: q.Get("q"), Category: q.Get("category"),
	})
}

func (a *API) getProduct(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Product(r.Context(), id)
}

func (a *API) me(_ *http.Request, u model.User) (any, error) { return u, nil }

func (a *API) topUp(r *http.Request, u model.User) (any, error) {
	var in struct {
		AmountCents int64 `json:"amountCents"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.TopUp(r.Context(), u.ID, in.AmountCents)
}

func (a *API) getCart(r *http.Request, u model.User) (any, error) {
	return a.svc.Cart(r.Context(), u.ID)
}

func (a *API) addToCart(r *http.Request, u model.User) (any, error) {
	var in struct {
		ProductID int64 `json:"productId"`
		Quantity  int   `json:"quantity"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.AddToCart(r.Context(), u.ID, in.ProductID, in.Quantity)
}

func (a *API) setCartQuantity(r *http.Request, u model.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Quantity int `json:"quantity"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.SetCartQuantity(r.Context(), u.ID, id, in.Quantity)
}

func (a *API) removeFromCart(r *http.Request, u model.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.SetCartQuantity(r.Context(), u.ID, id, 0)
}

type checkoutInput struct {
	Coupon string `json:"coupon"`
}

func (a *API) quote(r *http.Request, u model.User) (any, error) {
	var in checkoutInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Quote(r.Context(), u.ID, in.Coupon)
}

func (a *API) checkout(r *http.Request, u model.User) (any, error) {
	var in checkoutInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Checkout(r.Context(), u.ID, in.Coupon, r.Header.Get("Idempotency-Key"))
}

func (a *API) listOrders(r *http.Request, u model.User) (any, error) {
	return store.ListOrders(r.Context(), a.pool, u.ID)
}

func (a *API) getOrder(r *http.Request, u model.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Order(r.Context(), u.ID, id)
}

func (a *API) pay(r *http.Request, u model.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Method string `json:"method"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Pay(r.Context(), u.ID, id, in.Method)
}

func (a *API) cancel(r *http.Request, u model.User) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return a.svc.Cancel(r.Context(), u.ID, id)
}

// orderEvents streams status changes of one order as server-sent events.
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
	if _, err := a.svc.Order(r.Context(), u.ID, id); err != nil {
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
