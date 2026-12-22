package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"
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
func (a *API) adminListProducts(c *echo.Context) error {
	products, err := a.svc.Catalog.Products(c.Request().Context(), catalog.Filter{IncludeInactive: true})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, products)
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
func (a *API) createProduct(c *echo.Context) error {
	var in application.ProductInput
	if err := decode(c, &in); err != nil {
		return err
	}
	product, err := a.svc.Catalog.Create(c.Request().Context(), in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, product)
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
func (a *API) updateProduct(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in application.ProductInput
	if err := decode(c, &in); err != nil {
		return err
	}
	product, err := a.svc.Catalog.Update(c.Request().Context(), id, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, product)
}

type restockInput struct {
	Quantity int    `json:"quantity" validate:"min=1" message:"Restock at least one unit."`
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
func (a *API) restock(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in restockInput
	if err := decode(c, &in); err != nil {
		return err
	}
	product, err := a.svc.Catalog.Restock(c.Request().Context(), id, in.Quantity, in.Note)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, product)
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
func (a *API) listMovements(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	movements, err := a.svc.Catalog.Movements(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, movements)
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
func (a *API) adminListOrders(c *echo.Context) error {
	orders, err := a.svc.Orders.Orders(c.Request().Context(), 0)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, orders)
}

type statusInput struct {
	Status order.Status `json:"status" validate:"oneof=shipped delivered" message:"An order can only be marked shipped or delivered."`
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
func (a *API) setStatus(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in statusInput
	if err := decode(c, &in); err != nil {
		return err
	}
	order, err := a.svc.Orders.Advance(c.Request().Context(), id, in.Status)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
}

type refundInput struct {
	AmountCents int64 `json:"amountCents" validate:"min=1" message:"Refund an amount above zero."`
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
func (a *API) refund(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in refundInput
	if err := decode(c, &in); err != nil {
		return err
	}
	order, err := a.svc.Orders.Refund(c.Request().Context(), id, in.AmountCents)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, order)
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
func (a *API) dashboard(c *echo.Context) error {
	dashboard, err := a.svc.Reports.Dashboard(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, dashboard)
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
func (a *API) getProvider(c *echo.Context) error {
	return c.JSON(http.StatusOK, providerView{Settings: a.provider.Settings(), Charges: a.provider.Ledger()})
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
func (a *API) configureProvider(c *echo.Context) error {
	var in cardprovider.Settings
	if err := decode(c, &in); err != nil {
		return err
	}
	a.provider.Configure(in)
	return a.getProvider(c)
}
