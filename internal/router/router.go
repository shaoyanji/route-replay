// Package router defines the interface a routing strategy must implement to be
// scored by route-replay.
//
// The whole point of this package is neutrality. A harness that only scores its
// author's router is a marketing page. Any router that implements Strategy can
// be dropped in and measured against the same historical flow, and the score
// means the same thing for all of them.
package router

import (
	"errors"
	"fmt"
	"math/big"
)

// Token is an asset identifier. Symbol is for humans; Address is the identity.
type Token struct {
	Symbol  string `json:"symbol"`
	Address string `json:"address"`
	Chain   string `json:"chain"`
	// Decimals is the token's base-10 exponent, e.g. 6 for USDC.
	Decimals int `json:"decimals"`
}

// Key returns a stable identity for the token.
func (t Token) Key() string {
	if t.Chain == "" {
		return t.Address
	}
	return t.Chain + ":" + t.Address
}

// Amount is an integer amount of a token in its smallest unit.
type Amount struct {
	Token Token  `json:"token"`
	Units string `json:"units"` // decimal string, to survive JSON without float loss
}

// Big returns the amount as a big.Int.
func (a Amount) Big() (*big.Int, error) {
	n, ok := new(big.Int).SetString(a.Units, 10)
	if !ok {
		return nil, fmt.Errorf("router: bad amount %q", a.Units)
	}
	return n, nil
}

// Float returns the amount as a float64 in whole-token units. Lossy; for
// display and scoring only, never for accounting.
func (a Amount) Float() (float64, error) {
	n, err := a.Big()
	if err != nil {
		return 0, err
	}
	f := new(big.Float).SetInt(n)
	if a.Token.Decimals > 0 {
		div := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(a.Token.Decimals)), nil))
		f.Quo(f, div)
	}
	out, _ := f.Float64()
	return out, nil
}

// Intent is one historical trade to be replayed: a request to swap AmountIn of
// TokenIn for at least MinOut of TokenOut.
type Intent struct {
	ID        string `json:"id"`
	Timestamp int64  `json:"timestamp"` // unix seconds
	Trader    string `json:"trader"`
	TokenIn   Token  `json:"token_in"`
	TokenOut  Token  `json:"token_out"`
	AmountIn  Amount `json:"amount_in"`
	MinOut    Amount `json:"min_out"`
	// Chain is where the intent was originally settled.
	Chain string `json:"chain"`
}

// Validate checks the intent is internally consistent.
func (i Intent) Validate() error {
	if i.ID == "" {
		return errors.New("router: intent has no id")
	}
	if i.TokenIn.Key() == i.TokenOut.Key() {
		return fmt.Errorf("router: intent %s swaps a token for itself", i.ID)
	}
	if _, err := i.AmountIn.Big(); err != nil {
		return fmt.Errorf("router: intent %s: %w", i.ID, err)
	}
	if i.AmountIn.Token.Key() != i.TokenIn.Key() {
		return fmt.Errorf("router: intent %s: amount_in token does not match token_in", i.ID)
	}
	return nil
}

// Quote is a router's answer for one intent.
type Quote struct {
	IntentID string `json:"intent_id"`
	// AmountOut is what the router promises to deliver.
	AmountOut Amount `json:"amount_out"`
	// Venues are the pools or bridges the route uses, in order.
	Venues []string `json:"venues"`
	// GasUnits is the router's estimate of gas for the route.
	GasUnits uint64 `json:"gas_units"`
	// LatencyMs is the router's estimate of time to fill.
	LatencyMs uint64 `json:"latency_ms"`
	// FeeBps is the router's fee in basis points.
	FeeBps uint32 `json:"fee_bps"`
	// Filled reports whether the router could route this intent at all.
	Filled bool `json:"filled"`
	// Reason explains a non-fill.
	Reason string `json:"reason,omitempty"`
}

// Strategy is a routing strategy under test.
type Strategy interface {
	// Name identifies the strategy in the leaderboard.
	Name() string
	// Quote answers one intent. It must not mutate shared state between calls
	// in a way that depends on call order, or the replay is not reproducible.
	Quote(i Intent) (Quote, error)
}

// Func adapts a function to the Strategy interface.
type Func struct {
	StrategyName string
	Fn           func(Intent) (Quote, error)
}

// Name implements Strategy.
func (f Func) Name() string { return f.StrategyName }

// Quote implements Strategy.
func (f Func) Quote(i Intent) (Quote, error) { return f.Fn(i) }
