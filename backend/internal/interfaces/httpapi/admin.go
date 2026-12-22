package httpapi

import (
	"net/http"

	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/catalog"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/order"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/cardprovider"
)

// adminListProducts godoc
//
//	@Summary	List all products
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{array}	catalog.Product
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products [get]
func (a *API) adminListProducts(r *http.Request) (any, error) {
	return a.svc.Catalog.Products(r.Context(), catalog.Filter{IncludeInactive: true})
}

// createProduct godoc
//
//	@Summary	Create a product
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		body	body	application.ProductInput	true	"Request body"
//	@Success	200	{object}	catalog.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/products [post]
func (a *API) createProduct(r *http.Request) (any, error) {
	var in application.ProductInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Catalog.Create(r.Context(), in)
}

// updateProduct godoc
//
//	@Summary	Update product details
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Param		body	body	application.ProductInput	true	"Request body"
//	@Success	200	{object}	catalog.Product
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
	var in application.ProductInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return a.svc.Catalog.Update(r.Context(), id, in)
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
//	@Success	200	{object}	catalog.Product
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
	return a.svc.Catalog.Restock(r.Context(), id, in.Quantity, in.Note)
}

// listMovements godoc
//
//	@Summary	Stock history of a product
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Param		id	path	int	true	"Product ID"
//	@Success	200	{array}	catalog.StockMovement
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
	return a.svc.Catalog.Movements(r.Context(), id)
}

// adminListOrders godoc
//
//	@Summary	List all orders
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{array}	order.Order
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/orders [get]
func (a *API) adminListOrders(r *http.Request) (any, error) {
	return a.svc.Orders.Orders(r.Context(), 0)
}

type statusInput struct {
	Status order.Status `json:"status"`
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
//	@Success	200	{object}	order.Order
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
	return a.svc.Orders.Advance(r.Context(), id, in.Status)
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
//	@Success	200	{object}	order.Order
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
	return a.svc.Orders.Refund(r.Context(), id, in.AmountCents)
}

// dashboard godoc
//
//	@Summary	Dashboard figures
//	@Tags		admin
//	@Produce	json
//	@Security	UserID
//	@Success	200	{object}	application.Dashboard
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/dashboard [get]
func (a *API) dashboard(r *http.Request) (any, error) {
	return a.svc.Reports.Dashboard(r.Context())
}

type providerView struct {
	Settings cardprovider.Settings `json:"settings"`
	Charges  []cardprovider.Charge `json:"charges"`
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
//	@Param		body	body	cardprovider.Settings	true	"Request body"
//	@Success	200	{object}	providerView
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	403	{object}	errorResponse
//	@Failure	500	{object}	errorResponse
//	@Router		/admin/provider [put]
func (a *API) configureProvider(r *http.Request) (any, error) {
	var in cardprovider.Settings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.DelayMs < 0 || in.DelayMs > 60000 || in.FailureRate < 0 || in.FailureRate > 1 {
		return nil, badRequest("Use a delay of 0 to 60000 ms and a failure rate of 0 to 1.")
	}
	a.provider.Configure(in)
	return a.getProvider(r)
}
