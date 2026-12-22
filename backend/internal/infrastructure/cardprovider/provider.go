// Package cardprovider contains a fake card provider and the client the shop uses
// to talk to it. The provider keeps its own ledger, like a real one would.
package cardprovider

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
)

type Settings struct {
	DelayMs     int64   `json:"delayMs" validate:"min=0,max=60000" message:"Use a delay of 0 to 60000 ms and a failure rate of 0 to 1."`
	FailureRate float64 `json:"failureRate" validate:"min=0,max=1" message:"Use a delay of 0 to 60000 ms and a failure rate of 0 to 1."`
}

type Charge struct {
	ID            string    `json:"id"`
	OrderID       int64     `json:"orderId"`
	AmountCents   int64     `json:"amountCents"`
	RefundedCents int64     `json:"refundedCents"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Provider struct {
	mu       sync.Mutex
	settings Settings
	charges  []*Charge
}

func NewProvider(s Settings) *Provider {
	return &Provider{settings: s}
}

func (p *Provider) Settings() Settings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.settings
}

func (p *Provider) Configure(s Settings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.settings = s
}

// simulate waits like a network call would and sometimes fails.
func (p *Provider) simulate() error {
	s := p.Settings()
	time.Sleep(time.Duration(s.DelayMs) * time.Millisecond)
	if rand.Float64() < s.FailureRate {
		return payment.ErrDeclined
	}
	return nil
}

func (p *Provider) Charge(orderID, cents int64) (string, error) {
	if cents <= 0 {
		return "", fmt.Errorf("%w: invalid amount", payment.ErrDeclined)
	}
	if err := p.simulate(); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	c := &Charge{
		ID:          fmt.Sprintf("ch_%d_%d", time.Now().UnixNano(), len(p.charges)+1),
		OrderID:     orderID,
		AmountCents: cents,
		CreatedAt:   time.Now(),
	}
	p.charges = append(p.charges, c)
	return c.ID, nil
}

func (p *Provider) Refund(chargeID string, cents int64) error {
	if err := p.simulate(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.charges {
		if c.ID != chargeID {
			continue
		}
		if cents <= 0 || c.RefundedCents+cents > c.AmountCents {
			return fmt.Errorf("%w: invalid refund amount", payment.ErrDeclined)
		}
		c.RefundedCents += cents
		return nil
	}
	return fmt.Errorf("%w: unknown charge", payment.ErrDeclined)
}

// Ledger returns a copy of every charge, newest first.
func (p *Provider) Ledger() []Charge {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Charge, 0, len(p.charges))
	for i := len(p.charges) - 1; i >= 0; i-- {
		out = append(out, *p.charges[i])
	}
	return out
}
