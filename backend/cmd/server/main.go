package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/api"
	"github.com/phucvinh57/formal-verification-example/backend/internal/cache"
	"github.com/phucvinh57/formal-verification-example/backend/internal/config"
	"github.com/phucvinh57/formal-verification-example/backend/internal/events"
	"github.com/phucvinh57/formal-verification-example/backend/internal/payment"
	"github.com/phucvinh57/formal-verification-example/backend/internal/service"
	"github.com/phucvinh57/formal-verification-example/backend/internal/store"
	"github.com/phucvinh57/formal-verification-example/backend/internal/worker"
)

// @title						Corner Shop API
// @version					1.0
// @BasePath					/api
// @securityDefinitions.apikey	UserID
// @in							header
// @name						X-User-ID
func main() {
	reset := flag.Bool("reset", false, "recreate the database with the demo data, then exit")
	flag.Parse()
	if err := run(*reset); err != nil {
		log.Fatal(err)
	}
}

func run(reset bool) error {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if reset {
		if err := store.Reset(ctx, pool); err != nil {
			return err
		}
	}
	if err := store.Migrate(ctx, pool); err != nil {
		return err
	}
	if reset {
		log.Print("database reset")
		return nil
	}

	provider := payment.NewProvider(payment.Settings{
		DelayMs: cfg.PaymentDelay.Milliseconds(), FailureRate: cfg.PaymentFailureRate,
	})
	hub := events.NewHub()
	svc := service.New(pool, cache.NewProducts(cfg.ProductCacheTTL), hub,
		payment.NewClient(provider, cfg.PaymentTimeout), cfg.OrderTTL)

	var jobs sync.WaitGroup
	jobs.Go(func() { worker.RunExpiry(ctx, svc, cfg.ExpiryInterval) })
	defer jobs.Wait()
	defer stop()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(pool, svc, hub, provider),
		ReadHeaderTimeout: 5 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Printf("listening on http://%s", cfg.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// Event streams stay open until their browsers leave.
		if errors.Is(err, context.DeadlineExceeded) {
			return srv.Close()
		}
		return err
	}
	return nil
}
