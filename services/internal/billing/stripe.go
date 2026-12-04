package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StripeConfig is read from the environment. Every field is optional; with
// nothing set, the webhook ignores deliveries and usage reporting is a no-op.
type StripeConfig struct {
	// WebhookSecret is the endpoint signing secret (whsec_...).
	WebhookSecret string
	// SecretKey is the API key used for usage reporting (sk_...).
	SecretKey string
	// MeterEventName is the Stripe billing meter that run usage is sent to.
	MeterEventName string
	// PriceToPlan maps Stripe price ids to plan ids.
	PriceToPlan map[string]string
	// APIBase overrides https://api.stripe.com, for tests.
	APIBase string
}

// StripeConfigFromEnv builds a StripeConfig from getenv (normally os.Getenv).
func StripeConfigFromEnv(getenv func(string) string) StripeConfig {
	c := StripeConfig{
		WebhookSecret:  getenv("STRIPE_WEBHOOK_SECRET"),
		SecretKey:      getenv("STRIPE_SECRET_KEY"),
		MeterEventName: getenv("STRIPE_METER_EVENT_NAME"),
		PriceToPlan:    map[string]string{},
		APIBase:        "https://api.stripe.com",
	}
	if c.MeterEventName == "" {
		c.MeterEventName = "routereplay_runs"
	}
	if v := getenv("STRIPE_PRICE_TEAM"); v != "" {
		c.PriceToPlan[v] = PlanTeam
	}
	if v := getenv("STRIPE_PRICE_ENTERPRISE"); v != "" {
		c.PriceToPlan[v] = PlanEnterprise
	}
	return c
}

// WebhookEnabled reports whether webhook deliveries can be verified.
func (c StripeConfig) WebhookEnabled() bool { return c.WebhookSecret != "" }

// ReportingEnabled reports whether usage can be sent to Stripe.
func (c StripeConfig) ReportingEnabled() bool { return c.SecretKey != "" }

// Signature verification errors.
var (
	ErrNoSignature     = errors.New("billing: missing Stripe-Signature header")
	ErrBadSignature    = errors.New("billing: signature does not match")
	ErrStaleSignature  = errors.New("billing: signature timestamp outside tolerance")
	ErrWebhookDisabled = errors.New("billing: STRIPE_WEBHOOK_SECRET is not set")
)

// DefaultSigTolerance is how far a webhook timestamp may be from now, which
// bounds how long a captured delivery can be replayed.
const DefaultSigTolerance = 5 * time.Minute

// VerifySignature checks a Stripe-Signature header against the raw request
// body, following Stripe's documented scheme: HMAC-SHA256 over
// "<timestamp>.<body>" with the endpoint secret, compared against every v1
// signature in the header, with the timestamp within tolerance of now.
func VerifySignature(payload []byte, header, secret string, now time.Time, tolerance time.Duration) error {
	if secret == "" {
		return ErrWebhookDisabled
	}
	if header == "" {
		return ErrNoSignature
	}
	var ts int64
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return ErrBadSignature
			}
			ts = n
		case "v1":
			b, err := hex.DecodeString(v)
			if err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return ErrBadSignature
	}
	if d := now.Sub(time.Unix(ts, 0)); d > tolerance || d < -tolerance {
		return ErrStaleSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(payload)
	want := mac.Sum(nil)
	for _, s := range sigs {
		if hmac.Equal(s, want) {
			return nil
		}
	}
	return ErrBadSignature
}

// SignPayload produces a Stripe-Signature header for payload. It exists for
// tests and local tooling that need to send a valid webhook.
func SignPayload(payload []byte, secret string, ts time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts.Unix())
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts.Unix(), hex.EncodeToString(mac.Sum(nil)))
}

// Event is the subset of a Stripe event envelope the platform reads.
type Event struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Created int64  `json:"created"`
	Data    struct {
		Object json.RawMessage `json:"object"`
	} `json:"data"`
}

// SubscriptionUpdate is a Stripe subscription event reduced to what the
// platform stores.
type SubscriptionUpdate struct {
	EventID           string
	EventType         string
	EventCreated      time.Time
	SubscriptionID    string
	CustomerID        string
	OrgID             string // from subscription metadata.org_id, if set
	Status            string
	PlanID            string // effective plan: free once the subscription lapses
	PeriodStart       *time.Time
	PeriodEnd         *time.Time
	CancelAtPeriodEnd bool
}

type stripeSubscription struct {
	ID                 string            `json:"id"`
	Customer           string            `json:"customer"`
	Status             string            `json:"status"`
	CurrentPeriodStart int64             `json:"current_period_start"`
	CurrentPeriodEnd   int64             `json:"current_period_end"`
	CancelAtPeriodEnd  bool              `json:"cancel_at_period_end"`
	Metadata           map[string]string `json:"metadata"`
	Items              struct {
		Data []struct {
			CurrentPeriodStart int64 `json:"current_period_start"`
			CurrentPeriodEnd   int64 `json:"current_period_end"`
			Price              struct {
				ID string `json:"id"`
			} `json:"price"`
		} `json:"data"`
	} `json:"items"`
}

// ErrUnknownPrice is returned when a live subscription's price maps to no plan.
var ErrUnknownPrice = errors.New("billing: subscription price is not mapped to a plan")

// IsSubscriptionEvent reports whether an event type is part of the
// subscription lifecycle the platform tracks.
func IsSubscriptionEvent(t string) bool {
	switch t {
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		return true
	}
	return false
}

// ParseSubscriptionEvent maps a customer.subscription.* event to an update.
func (c StripeConfig) ParseSubscriptionEvent(ev Event) (SubscriptionUpdate, error) {
	var s stripeSubscription
	if err := json.Unmarshal(ev.Data.Object, &s); err != nil {
		return SubscriptionUpdate{}, fmt.Errorf("billing: decode subscription: %w", err)
	}
	if s.ID == "" || s.Customer == "" {
		return SubscriptionUpdate{}, errors.New("billing: subscription has no id or customer")
	}
	u := SubscriptionUpdate{
		EventID:           ev.ID,
		EventType:         ev.Type,
		EventCreated:      time.Unix(ev.Created, 0).UTC(),
		SubscriptionID:    s.ID,
		CustomerID:        s.Customer,
		OrgID:             s.Metadata["org_id"],
		Status:            s.Status,
		CancelAtPeriodEnd: s.CancelAtPeriodEnd,
	}
	start, end := s.CurrentPeriodStart, s.CurrentPeriodEnd
	var price string
	if len(s.Items.Data) > 0 {
		price = s.Items.Data[0].Price.ID
		// Newer API versions carry the period on the item, not the subscription.
		if start == 0 {
			start, end = s.Items.Data[0].CurrentPeriodStart, s.Items.Data[0].CurrentPeriodEnd
		}
	}
	if start > 0 && end > start {
		ps, pe := time.Unix(start, 0).UTC(), time.Unix(end, 0).UTC()
		u.PeriodStart, u.PeriodEnd = &ps, &pe
	}
	if ev.Type == "customer.subscription.deleted" || !liveStatus(s.Status) {
		u.PlanID = PlanFree
		return u, nil
	}
	plan, ok := c.PriceToPlan[price]
	if !ok {
		return u, fmt.Errorf("%w: %q", ErrUnknownPrice, price)
	}
	u.PlanID = plan
	return u, nil
}

// liveStatus reports whether a Stripe subscription status still grants the
// paid plan. past_due keeps access while Stripe retries the card.
func liveStatus(s string) bool {
	switch s {
	case "active", "trialing", "past_due":
		return true
	}
	return false
}

// UsageRecord is one metered unit to report.
type UsageRecord struct {
	// IdempotencyKey is sent as the meter event identifier so a retry is
	// counted once by Stripe.
	IdempotencyKey string
	CustomerID     string
	Quantity       int64
	OccurredAt     time.Time
}

// UsageReporter sends metered usage to the billing provider.
type UsageReporter interface {
	// Enabled reports whether Report does anything.
	Enabled() bool
	// Report sends one usage record.
	Report(ctx context.Context, r UsageRecord) error
}

// NewUsageReporter returns a Stripe meter-event reporter when a secret key is
// configured, and a no-op reporter otherwise.
func NewUsageReporter(c StripeConfig, client *http.Client) UsageReporter {
	if !c.ReportingEnabled() {
		return NoopReporter{}
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &stripeReporter{cfg: c, client: client}
}

// NoopReporter discards usage. It is what runs when Stripe is not configured.
type NoopReporter struct{}

// Enabled implements UsageReporter.
func (NoopReporter) Enabled() bool { return false }

// Report implements UsageReporter.
func (NoopReporter) Report(context.Context, UsageRecord) error { return nil }

type stripeReporter struct {
	cfg    StripeConfig
	client *http.Client
}

func (r *stripeReporter) Enabled() bool { return true }

// Report posts a billing meter event. The secret key goes in the
// Authorization header only and is never included in returned errors.
func (r *stripeReporter) Report(ctx context.Context, u UsageRecord) error {
	form := url.Values{}
	form.Set("event_name", r.cfg.MeterEventName)
	form.Set("identifier", u.IdempotencyKey)
	form.Set("timestamp", strconv.FormatInt(u.OccurredAt.Unix(), 10))
	form.Set("payload[stripe_customer_id]", u.CustomerID)
	form.Set("payload[value]", strconv.FormatInt(u.Quantity, 10))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.cfg.APIBase+"/v1/billing/meter_events", strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("billing: build meter request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.cfg.SecretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Idempotency-Key", u.IdempotencyKey)
	resp, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("billing: send meter event: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("billing: meter event rejected with HTTP %d", resp.StatusCode)
	}
	return nil
}
