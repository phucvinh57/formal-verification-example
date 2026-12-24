// Package httpapi exposes the shop over HTTP as JSON.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	_ "github.com/phucvinh57/formal-verification-example/backend/docs" // registers the OpenAPI spec
	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/customer"
	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/shared"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/cardprovider"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/events"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type API struct {
	svc      application.Services
	hub      *events.Hub
	provider *cardprovider.Provider
}

// New returns the Echo server with every route registered.
func New(svc application.Services, hub *events.Hub, provider *cardprovider.Provider) *echo.Echo {
	a := &API{svc: svc, hub: hub, provider: provider}
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.Default(),
		HTTPErrorHandler: handleError,
		Validator:        newInputValidator(),
		// Otherwise unknown routes run the group middleware and answer 401 instead of 404.
		NoGroupAutoRegister404Routes: true,
	})

	e.GET("/swagger/*", echo.WrapHandler(httpSwagger.WrapHandler))

	public := e.Group("/api")
	public.GET("/users", a.listUsers)
	public.GET("/products", a.listProducts)
	public.GET("/products/:id", a.getProduct)

	user := e.Group("/api", a.requireUser)
	user.GET("/me", a.me)
	user.POST("/wallet/topup", a.topUp)
	user.GET("/cart", a.getCart)
	user.POST("/cart/items", a.addToCart)
	user.PATCH("/cart/items/:id", a.setCartQuantity)
	user.DELETE("/cart/items/:id", a.removeFromCart)
	user.POST("/cart/items/:id/remove-one", a.removeOneFromCart)
	user.POST("/checkout/quote", a.quote)
	user.POST("/checkout", a.checkout)
	user.GET("/orders", a.listOrders)
	user.GET("/orders/:id", a.getOrder)
	user.POST("/orders/:id/pay", a.pay)
	user.POST("/orders/:id/cancel", a.cancel)
	user.GET("/orders/:id/events", a.orderEvents)

	admin := e.Group("/api/admin", a.requireUser, requireAdmin)
	admin.GET("/products", a.adminListProducts)
	admin.POST("/products", a.createProduct)
	admin.PATCH("/products/:id", a.updateProduct)
	admin.POST("/products/:id/restock", a.restock)
	admin.GET("/products/:id/movements", a.listMovements)
	admin.GET("/orders", a.adminListOrders)
	admin.POST("/orders/:id/status", a.setStatus)
	admin.POST("/orders/:id/refund", a.refund)
	admin.GET("/dashboard", a.dashboard)
	admin.GET("/provider", a.getProvider)
	admin.PUT("/provider", a.configureProvider)
	return e
}

type errorResponse struct {
	Error string `json:"error"`
	// Code is set for problems that clients may want to recognise.
	Code string `json:"code,omitempty"`
}

func badRequest(message string) error {
	return echo.NewHTTPError(http.StatusBadRequest, message)
}

// handleError turns any error returned by a handler or middleware into a JSON response.
func handleError(c *echo.Context, err error) {
	r := c.Request()
	if res, _ := echo.UnwrapResponse(c.Response()); res != nil && res.Committed {
		// Too late to send an error. Clients that left are not worth logging.
		if r.Context().Err() == nil {
			log.Printf("%s %s: write response: %v", r.Method, r.URL.Path, err)
		}
		return
	}

	status, message, code := http.StatusInternalServerError, "Something went wrong.", ""
	var he *echo.HTTPError
	var se *shared.Error
	var coder echo.HTTPStatusCoder
	switch {
	case errors.As(err, &he):
		status, message = he.Code, he.Message
	case errors.As(err, &se):
		message, code = se.Message, se.Code
		switch se.Kind {
		case shared.KindConflict:
			status = http.StatusConflict
		case shared.KindPayment:
			status = http.StatusPaymentRequired
		default:
			status = http.StatusBadRequest
		}
	case errors.Is(err, shared.ErrNotFound):
		status, message = http.StatusNotFound, "Not found."
	case errors.As(err, &coder): // Echo's own errors, such as an unknown route
		status = coder.StatusCode()
		message = http.StatusText(status)
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil:
		return
	default:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	if err := c.JSON(status, errorResponse{Error: message, Code: code}); err != nil {
		log.Printf("write response: %v", err)
	}
}

// decode reads the JSON body whatever its Content-Type, unlike c.Bind, and
// checks its validate tags.
func decode(c *echo.Context, into any) error {
	body := http.MaxBytesReader(c.Response(), c.Request().Body, 1<<20)
	if err := json.NewDecoder(body).Decode(into); err != nil {
		return badRequest("The request body isn't valid.")
	}
	return c.Validate(into)
}

func pathID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return 0, badRequest("The ID isn't valid.")
	}
	return id, nil
}

const userKey = "user"

// requireUser trusts the X-User-ID header: the demo has a user switcher
// instead of a login. EventSource can't set headers, so ?user= works too.
func (a *API) requireUser(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		raw := c.Request().Header.Get("X-User-ID")
		if raw == "" {
			raw = c.QueryParam("user")
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "Choose a user first.")
		}
		u, err := a.svc.Accounts.User(c.Request().Context(), id)
		if errors.Is(err, shared.ErrNotFound) {
			return echo.NewHTTPError(http.StatusUnauthorized, "That user doesn't exist.")
		}
		if err != nil {
			return err
		}
		c.Set(userKey, u)
		return next(c)
	}
}

// requireAdmin must run after requireUser.
func requireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !currentUser(c).IsAdmin() {
			return echo.NewHTTPError(http.StatusForbidden, "Admins only.")
		}
		return next(c)
	}
}

// currentUser returns the user stored by requireUser.
func currentUser(c *echo.Context) customer.User {
	return c.Get(userKey).(customer.User)
}
