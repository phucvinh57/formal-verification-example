package api

import (
	"net/http"

	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

// adminListProducts godoc
//
//	@Summary	List all products
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{array}	model.Product
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products [get]
func (a *API) adminListProducts(r *http.Request) (any, error) {
	return store.ListProducts(r.Context(), a.pool, store.ProductFilter{IncludeInactive: true})
}

// createProduct godoc
//
//	@Summary	Create a product
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	service.ProductInput	true	"Request body"
//	@Success	200	{object}	model.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products [post]
func (a *API) createProduct(r *http.Request) (any, error) {
	var in service.ProductInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.CreateProduct(r.Context(), in)
}

// updateProduct godoc
//
//	@Summary	Update product details
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Param		body	body	service.ProductInput	true	"Request body"
//	@Success	200	{object}	model.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products/{id} [patch]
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

type restockInput struct {
	Quantity int    `json:"quantity"`
	Note     string `json:"note"`
}

// restock godoc
//
//	@Summary	Restock a product
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Param		body	body	restockInput	true	"Request body"
//	@Success	200	{object}	model.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products/{id}/restock [post]
func (a *API) restock(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in restockInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Restock(r.Context(), id, in.Quantity, in.Note)
}

// listMovements godoc
//
//	@Summary	Stock history of a product
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Success	200	{array}	model.StockMovement
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products/{id}/movements [get]
func (a *API) listMovements(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	return store.ListMovements(r.Context(), a.pool, id)
}

// adminListOrders godoc
//
//	@Summary	List all orders
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{array}	model.Order
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/orders [get]
func (a *API) adminListOrders(r *http.Request) (any, error) {
	return store.ListOrders(r.Context(), a.pool, 0)
}

type statusInput struct {
	Status model.Status `json:"status"`
}

// setStatus godoc
//
//	@Summary	Mark an order shipped or delivered
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Param		body	body	statusInput	true	"Request body"
//	@Success	200	{object}	model.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/orders/{id}/status [post]
func (a *API) setStatus(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in statusInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Advance(r.Context(), id, in.Status)
}

type refundInput struct {
	AmountCents int64 `json:"amountCents"`
}

// refund godoc
//
//	@Summary	Refund an order
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Order ID"
//	@Param		body	body	refundInput	true	"Request body"
//	@Success	200	{object}	model.Order
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	402	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	409	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/orders/{id}/refund [post]
func (a *API) refund(r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var in refundInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Refund(r.Context(), id, in.AmountCents)
}

// dashboard godoc
//
//	@Summary	Dashboard figures
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{object}	model.Dashboard
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/dashboard [get]
func (a *API) dashboard(r *http.Request) (any, error) {
	return a.svc.Dashboard(r.Context())
}

type providerView struct {
	Settings payment.Settings `json:"settings"`
	Charges  []payment.Charge `json:"charges"`
}

// getProvider godoc
//
//	@Summary	Card provider settings and charges
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{object}	providerView
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/provider [get]
func (a *API) getProvider(*http.Request) (any, error) {
	return providerView{Settings: a.provider.Settings(), Charges: a.provider.Ledger()}, nil
}

// configureProvider godoc
//
//	@Summary	Set the card provider delay and failure rate
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	payment.Settings	true	"Request body"
//	@Success	200	{object}	providerView
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/provider [put]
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
