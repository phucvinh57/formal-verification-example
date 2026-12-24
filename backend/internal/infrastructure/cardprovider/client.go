package cardprovider

import (
	"time"

	"github.com/phucvinh57/formal-verification-example/backend/internal/domain/payment"
)

type Client struct {
	provider *Provider
	timeout  time.Duration
}

func NewClient(p *Provider, timeout time.Duration) *Client {
	return &Client{provider: p, timeout: timeout}
}

type chargeResult struct {
	id  string
	err error
}

// Charge takes a card payment. After the client's timeout it returns ErrTimeout and
// passes the provider's answer to late instead, once it arrives.
func (c *Client) Charge(orderID, cents int64, late func(chargeID string, err error)) (string, error) {
	result := make(chan chargeResult, 1)
	go func() {
		id, err := c.provider.Charge(orderID, cents)
		result <- chargeResult{id: id, err: err}
	}()

	select {
	case r := <-result:
		return r.id, r.err
	case <-time.After(c.timeout):
		go func() {
			r := <-result
			late(r.id, r.err)
		}()
		return "", payment.ErrTimeout
	}
}

func (c *Client) Refund(chargeID string, cents int64) error {
	return c.provider.Refund(chargeID, cents)
}
