// Package api exposes the shop over HTTP as JSON.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "github.com/phucvinh57/formal-verification-example/backend/docs" // registers the OpenAPI spec
	"github.com/phucvinh57/formal-verification-example/backend/internal/events"
	"github.com/phucvinh57/formal-verification-example/backend/internal/model"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
)

type API struct {
	pool     *pgxpool.Pool
	svc      *service.Service
	hub      *events.Hub
	provider *payment.Provider
}

func New(pool *pgxpool.Pool, svc *service.Service, hub *events.Hub, provider *payment.Provider) http.Handler {
	a := &API{pool: pool, svc: svc, hub: hub, provider: provider}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/users", handle(a.listUsers))
	mux.HandleFunc("GET /api/products", handle(a.listProducts))
	mux.HandleFunc("GET /api/products/{id}", handle(a.getProduct))

	mux.HandleFunc("GET /api/me", handle(a.user(a.me)))
	mux.HandleFunc("POST /api/wallet/topup", handle(a.user(a.topUp)))
	mux.HandleFunc("GET /api/cart", handle(a.user(a.getCart)))
	mux.HandleFunc("POST /api/cart/items", handle(a.user(a.addToCart)))
	mux.HandleFunc("PATCH /api/cart/items/{id}", handle(a.user(a.setCartQuantity)))
	mux.HandleFunc("DELETE /api/cart/items/{id}", handle(a.user(a.removeFromCart)))
	mux.HandleFunc("POST /api/checkout/quote", handle(a.user(a.quote)))
	mux.HandleFunc("POST /api/checkout", handle(a.user(a.checkout)))
	mux.HandleFunc("GET /api/orders", handle(a.user(a.listOrders)))
	mux.HandleFunc("GET /api/orders/{id}", handle(a.user(a.getOrder)))
	mux.HandleFunc("POST /api/orders/{id}/pay", handle(a.user(a.pay)))
	mux.HandleFunc("POST /api/orders/{id}/cancel", handle(a.user(a.cancel)))
	mux.HandleFunc("GET /api/orders/{id}/events", a.orderEvents)

	mux.HandleFunc("GET /api/admin/products", handle(a.admin(a.adminListProducts)))
	mux.HandleFunc("POST /api/admin/products", handle(a.admin(a.createProduct)))
	mux.HandleFunc("PATCH /api/admin/products/{id}", handle(a.admin(a.updateProduct)))
	mux.HandleFunc("POST /api/admin/products/{id}/restock", handle(a.admin(a.restock)))
	mux.HandleFunc("GET /api/admin/products/{id}/movements", handle(a.admin(a.listMovements)))
	mux.HandleFunc("GET /api/admin/orders", handle(a.admin(a.adminListOrders)))
	mux.HandleFunc("POST /api/admin/orders/{id}/status", handle(a.admin(a.setStatus)))
	mux.HandleFunc("POST /api/admin/orders/{id}/refund", handle(a.admin(a.refund)))
	mux.HandleFunc("GET /api/admin/dashboard", handle(a.admin(a.dashboard)))
	mux.HandleFunc("GET /api/admin/provider", handle(a.admin(a.getProvider)))
	mux.HandleFunc("PUT /api/admin/provider", handle(a.admin(a.configureProvider)))
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)
	return mux
}

type handlerFunc func(r *http.Request) (any, error)
type userHandlerFunc func(r *http.Request, u model.User) (any, error)

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func badRequest(message string) error { return &httpError{http.StatusBadRequest, message} }

func handle(fn handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := fn(r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, message := http.StatusInternalServerError, "Something went wrong."
	var he *httpError
	var se *service.Error
	switch {
	case errors.As(err, &he):
		status, message = he.status, he.message
	case errors.As(err, &se):
		message = se.Message
		switch se.Kind {
		case service.KindConflict:
			status = http.StatusConflict
		case service.KindPayment:
			status = http.StatusPaymentRequired
		default:
			status = http.StatusBadRequest
		}
	case errors.Is(err, store.ErrNotFound):
		status, message = http.StatusNotFound, "Not found."
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil:
		return
	default:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	writeJSON(w, status, errorResponse{Error: message})
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func decode(r *http.Request, into any) error {
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(into); err != nil {
		return badRequest("The request body isn't valid.")
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, badRequest("The ID isn't valid.")
	}
	return id, nil
}

// currentUser trusts the X-User-ID header: the demo has a user switcher
// instead of a login. EventSource can't set headers, so ?user= works too.
func (a *API) currentUser(r *http.Request) (model.User, error) {
	raw := r.Header.Get("X-User-ID")
	if raw == "" {
		raw = r.URL.Query().Get("user")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return model.User{}, &httpError{http.StatusUnauthorized, "Choose a user first."}
	}
	u, err := store.GetUser(r.Context(), a.pool, id)
	if errors.Is(err, store.ErrNotFound) {
		return u, &httpError{http.StatusUnauthorized, "That user doesn't exist."}
	}
	return u, err
}

func (a *API) user(fn userHandlerFunc) handlerFunc {
	return func(r *http.Request) (any, error) {
		u, err := a.currentUser(r)
		if err != nil {
			return nil, err
		}
		return fn(r, u)
	}
}

func (a *API) admin(fn handlerFunc) handlerFunc {
	return a.user(func(r *http.Request, u model.User) (any, error) {
		if u.Role != "admin" {
			return nil, &httpError{http.StatusForbidden, "Admins only."}
		}
		return fn(r)
	})
}
