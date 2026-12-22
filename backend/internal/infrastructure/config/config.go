// Package config reads server settings from the environment.
package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr               string
	DatabaseURL        string
	OrderTTL           time.Duration
	ExpiryInterval     time.Duration
	PaymentDelay       time.Duration
	PaymentTimeout     time.Duration
	PaymentFailureRate float64
	ProductCacheTTL    time.Duration
}

func Load() Config {
	return Config{
		Addr:               str("ADDR", "127.0.0.1:8080"),
		DatabaseURL:        str("DATABASE_URL", "postgres://shop:shop@127.0.0.1:5433/shop?sslmode=disable"),
		OrderTTL:           duration("ORDER_TTL", 15*time.Minute),
		ExpiryInterval:     duration("EXPIRY_INTERVAL", 10*time.Second),
		PaymentDelay:       duration("PAYMENT_DELAY", 300*time.Millisecond),
		PaymentTimeout:     duration("PAYMENT_TIMEOUT", 3*time.Second),
		PaymentFailureRate: float("PAYMENT_FAILURE_RATE", 0),
		ProductCacheTTL:    duration("PRODUCT_CACHE_TTL", 30*time.Second),
	}
}

func str(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Fatalf("%s: %v", key, err)
	}
	return d
}

func float(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Fatalf("%s: %v", key, err)
	}
	return f
}
