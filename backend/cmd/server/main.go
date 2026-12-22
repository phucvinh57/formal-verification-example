package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/phucvinh57/formal-verification-example/backend/internal/application"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/cache"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/cardprovider"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/config"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/events"
	"github.com/phucvinh57/formal-verification-example/backend/internal/infrastructure/postgres"
	"github.com/phucvinh57/formal-verification-example/backend/internal/interfaces/httpapi"
	"github.com/phucvinh57/formal-verification-example/backend/internal/interfaces/worker"
)

// @title						Corner Shop API
// @version						1.0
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

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if reset {
		if err := postgres.Reset(ctx, pool); err != nil {
			return err
		}
	}
	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}
	if reset {
		log.Print("database reset")
		return nil
	}

	provider := cardprovider.NewProvider(cardprovider.Settings{
		DelayMs:     cfg.PaymentDelay.Milliseconds(),
		FailureRate: cfg.PaymentFailureRate,
	})
	hub := events.NewHub()
	db := postgres.NewStore(pool)
	svc := application.NewServices(application.Dependencies{
		Store:    db,
		Reports:  db.Reports(),
		Cache:    cache.NewProducts(cfg.ProductCacheTTL),
		Events:   hub,
		Gateway:  cardprovider.NewClient(provider, cfg.PaymentTimeout),
		OrderTTL: cfg.OrderTTL,
	})

	var jobs sync.WaitGroup
	jobs.Go(func() { worker.RunExpiry(ctx, svc.Orders, cfg.ExpiryInterval) })
	defer jobs.Wait()
	defer stop()

	var srv *http.Server
	server := echo.StartConfig{
		Address:          cfg.Addr,
		HideBanner:       true,
		HidePort:         true,
		ListenerAddrFunc: func(addr net.Addr) { log.Printf("listening on http://%s", addr) },
		BeforeServeFunc: func(s *http.Server) error {
			srv = s
			s.ReadHeaderTimeout = 5 * time.Second
			s.ReadTimeout = 0 // Echo's default of 30s would cut off event streams.
			s.RegisterOnShutdown(func() { log.Print("shutting down") })
			return nil
		},
		GracefulTimeout: 5 * time.Second,
		OnShutdownError: func(err error) {
			// Event streams stay open until their browsers leave.
			if !errors.Is(err, context.DeadlineExceeded) {
				log.Printf("shut down: %v", err)
			}
			_ = srv.Close()
		},
	}
	return server.Start(ctx, httpapi.New(svc, hub, provider))
}
