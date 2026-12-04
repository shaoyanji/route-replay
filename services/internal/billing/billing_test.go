package billing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPlansAreOrderedByGenerosity(t *testing.T) {
	ps := Plans()
	if len(ps) != 3 || ps[0].ID != PlanFree || ps[1].ID != PlanTeam || ps[2].ID != PlanEnterprise {
		t.Fatalf("unexpected plans %+v", ps)
	}
	for i := 1; i < len(ps); i++ {
		if ps[i].RunsPerPeriod <= ps[i-1].RunsPerPeriod || ps[i].MaxDatasetBytes <= ps[i-1].MaxDatasetBytes {
			t.Errorf("%s is not more generous than %s", ps[i].ID, ps[i-1].ID)
		}
	}
}

func TestMustLookupFallsBackToFree(t *testing.T) {
	if got := MustLookup("platinum"); got.ID != PlanFree {
		t.Fatalf("MustLookup(unknown) = %s, want free", got.ID)
	}
	if got := MustLookup(PlanTeam); got.ID != PlanTeam {
		t.Fatalf("MustLookup(team) = %s", got.ID)
	}
}

func TestRunQuotaAllowsUpToTheLimit(t *testing.T) {
	p := Plan{ID: "t", RunsPerPeriod: 3}
	for used := 0; used < 3; used++ {
		if err := CheckRunQuota(p, used); err != nil {
			t.Errorf("used=%d: %v", used, err)
		}
	}
	err := CheckRunQuota(p, 3)
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("used=3: got %v, want ErrQuotaExceeded", err)
	}
	var qe *QuotaError
	if !errors.As(err, &qe) || qe.Limit != 3 || qe.Used != 3 {
		t.Fatalf("QuotaError = %+v", qe)
	}
}

func TestDatasetSizeLimit(t *testing.T) {
	p := Plan{ID: "t", MaxDatasetBytes: 100}
	if err := CheckDatasetSize(p, 100); err != nil {
		t.Errorf("at limit: %v", err)
	}
	if err := CheckDatasetSize(p, 101); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("over limit: %v", err)
	}
}

func TestCalendarMonth(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.FixedZone("x", -5*3600))
	p := CalendarMonth(now) // 2027-01-01 04:59 UTC
	if p.Start != time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) || p.End != time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("CalendarMonth = %v .. %v", p.Start, p.End)
	}
	if !p.Contains(p.Start) || p.Contains(p.End) {
		t.Fatal("period must be half-open")
	}
}

func TestCurrentPeriodPrefersLiveSubscription(t *testing.T) {
	now := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	s, e := now.AddDate(0, 0, -5), now.AddDate(0, 0, 25)
	if p := CurrentPeriod(now, &s, &e); p.Start != s || p.End != e {
		t.Fatalf("got %v", p)
	}
	stale := now.AddDate(0, 0, -1)
	if p := CurrentPeriod(now, &s, &stale); p != CalendarMonth(now) {
		t.Fatalf("expired subscription period should fall back to calendar month, got %v", p)
	}
	if p := CurrentPeriod(now, nil, nil); p != CalendarMonth(now) {
		t.Fatalf("got %v", p)
	}
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1_800_000_000, 0)
	h := SignPayload(body, "whsec_test", now)

	if err := VerifySignature(body, h, "whsec_test", now, DefaultSigTolerance); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifySignature(body, h, "", now, DefaultSigTolerance); !errors.Is(err, ErrWebhookDisabled) {
		t.Errorf("no secret: %v", err)
	}
	if err := VerifySignature(body, "", "whsec_test", now, DefaultSigTolerance); !errors.Is(err, ErrNoSignature) {
		t.Errorf("no header: %v", err)
	}
	if err := VerifySignature([]byte(`{"id":"evt_2"}`), h, "whsec_test", now, DefaultSigTolerance); !errors.Is(err, ErrBadSignature) {
		t.Errorf("tampered body: %v", err)
	}
	if err := VerifySignature(body, h, "whsec_other", now, DefaultSigTolerance); !errors.Is(err, ErrBadSignature) {
		t.Errorf("wrong secret: %v", err)
	}
	if err := VerifySignature(body, h, "whsec_test", now.Add(10*time.Minute), DefaultSigTolerance); !errors.Is(err, ErrStaleSignature) {
		t.Errorf("replayed: %v", err)
	}
	if err := VerifySignature(body, "t=abc,v1=zz", "whsec_test", now, DefaultSigTolerance); !errors.Is(err, ErrBadSignature) {
		t.Errorf("garbage header: %v", err)
	}
	// Stripe sends several v1 signatures during secret rotation.
	multi := h + ",v1=" + strings.Repeat("0", 64)
	if err := VerifySignature(body, multi, "whsec_test", now, DefaultSigTolerance); err != nil {
		t.Errorf("rotation header rejected: %v", err)
	}
}

func subEvent(t *testing.T, typ, status, price string) Event {
	t.Helper()
	obj := map[string]any{
		"id": "sub_1", "customer": "cus_1", "status": status,
		"current_period_start": 1_800_000_000, "current_period_end": 1_802_592_000,
		"metadata": map[string]string{"org_id": "org-1"},
		"items":    map[string]any{"data": []any{map[string]any{"price": map[string]string{"id": price}}}},
	}
	b, _ := json.Marshal(obj)
	ev := Event{ID: "evt_1", Type: typ, Created: 1_800_000_100}
	ev.Data.Object = b
	return ev
}

func TestParseSubscriptionEventMapsPriceToPlan(t *testing.T) {
	c := StripeConfigFromEnv(func(k string) string {
		return map[string]string{"STRIPE_PRICE_TEAM": "price_team"}[k]
	})
	u, err := c.ParseSubscriptionEvent(subEvent(t, "customer.subscription.updated", "active", "price_team"))
	if err != nil {
		t.Fatal(err)
	}
	if u.PlanID != PlanTeam || u.OrgID != "org-1" || u.CustomerID != "cus_1" || u.PeriodEnd == nil {
		t.Fatalf("update = %+v", u)
	}
	if _, err := c.ParseSubscriptionEvent(subEvent(t, "customer.subscription.updated", "active", "price_x")); !errors.Is(err, ErrUnknownPrice) {
		t.Fatalf("unknown price: %v", err)
	}
}

func TestParseSubscriptionEventDowngradesLapsedSubscriptions(t *testing.T) {
	c := StripeConfig{PriceToPlan: map[string]string{"price_team": PlanTeam}}
	for _, tc := range []struct{ typ, status string }{
		{"customer.subscription.deleted", "canceled"},
		{"customer.subscription.updated", "unpaid"},
		{"customer.subscription.updated", "incomplete_expired"},
	} {
		u, err := c.ParseSubscriptionEvent(subEvent(t, tc.typ, tc.status, "price_team"))
		if err != nil || u.PlanID != PlanFree {
			t.Errorf("%s/%s: plan=%s err=%v", tc.typ, tc.status, u.PlanID, err)
		}
	}
}

func TestNoopReporterWhenUnconfigured(t *testing.T) {
	r := NewUsageReporter(StripeConfig{}, nil)
	if r.Enabled() {
		t.Fatal("reporter enabled without a secret key")
	}
	if err := r.Report(context.Background(), UsageRecord{}); err != nil {
		t.Fatal(err)
	}
}

func TestStripeReporterPostsMeterEvent(t *testing.T) {
	var got url.Values
	var auth, idem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(b))
		auth, idem = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		if r.URL.Path != "/v1/billing/meter_events" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	r := NewUsageReporter(StripeConfig{SecretKey: "sk_test", MeterEventName: "runs", APIBase: srv.URL}, srv.Client())
	err := r.Report(context.Background(), UsageRecord{IdempotencyKey: "run:1", CustomerID: "cus_1", Quantity: 1, OccurredAt: time.Unix(10, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("event_name") != "runs" || got.Get("payload[stripe_customer_id]") != "cus_1" || got.Get("payload[value]") != "1" || got.Get("identifier") != "run:1" {
		t.Fatalf("form = %v", got)
	}
	if auth != "Bearer sk_test" || idem != "run:1" {
		t.Fatalf("headers auth=%q idem=%q", auth, idem)
	}
}

func TestStripeReporterErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	r := NewUsageReporter(StripeConfig{SecretKey: "sk_test_secret", APIBase: srv.URL}, srv.Client())
	err := r.Report(context.Background(), UsageRecord{IdempotencyKey: "k", OccurredAt: time.Unix(1, 0)})
	if err == nil || strings.Contains(err.Error(), "sk_test_secret") {
		t.Fatalf("err = %v", err)
	}
}
