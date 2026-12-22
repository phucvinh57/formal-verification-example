package api

import (
	"net/http"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

func (a *API) adminListProducts(r *http.Request) (any, error) {
	return store.ListProducts(r.Context(), a.pool, store.ProductFilter{IncludeInactive: true})
}

func (a *API) createProduct(r *http.Request) (any, error) {
	var in service.ProductInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.CreateProduct(r.Context(), in)
}

func (a *API) updateProduct(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in service.ProductInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.UpdateProduct(r.Context(), id, in)
}

func (a *API) restock(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Quantity int    `json:"quantity"`
		Note     string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Restock(r.Context(), id, in.Quantity, in.Note)
}

func (a *API) listMovements(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return store.ListMovements(r.Context(), a.pool, id)
}

func (a *API) adminListOrders(r *http.Request) (any, error) {
	return store.ListOrders(r.Context(), a.pool, 0)
}

func (a *API) setStatus(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		Status model.Status `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Advance(r.Context(), id, in.Status)
}

func (a *API) refund(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		AmountCents int64 `json:"amountCents"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Refund(r.Context(), id, in.AmountCents)
}

func (a *API) dashboard(r *http.Request) (any, error) {
	return a.svc.Dashboard(r.Context())
}

type providerView struct {
	Settings payment.Settings `json:"settings"`
	Charges  []payment.Charge `json:"charges"`
}

func (a *API) getProvider(*http.Request) (any, error) {
	return providerView{Settings: a.provider.Settings(), Charges: a.provider.Ledger()}, nil
}

func (a *API) configureProvider(r *http.Request) (any, error) {
	var in payment.Settings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.DelayMs < 0 || in.DelayMs > 60000 || in.FailureRate < 0 || in.FailureRate > 1 {
		return nil, badRequest("Use a delay of 0 to 60000 ms and a failure rate of 0 to 1.")
	}
	a.provider.Configure(in)
	return a.getProvider(r)
}
