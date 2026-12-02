package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/services/api/internal/ratelimit"
	"github.com/shaoyanji/route-replay/services/internal/apikey"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

const (
	orgID = "00000000-0000-4000-8000-000000000001"
	dsID  = "00000000-0000-4000-8000-0000000000d1"
)

// fakeStore is an in-memory Store with just enough behavior to exercise the
// HTTP layer. Real SQL is covered by the integration tests.
type fakeStore struct {
	mu       sync.Mutex
	key      apikey.Key
	plan     string
	datasets map[string]store.Dataset // by sha
	entries  []leaderboard.Entry
	runs     int
	submits  []store.SubmitInput
	updates  []billing.SubscriptionUpdate
	pingErr  error
}

func newFake(t *testing.T) *fakeStore {
	k, err := apikey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return &fakeStore{key: k, plan: "free", datasets: map[string]store.Dataset{}}
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) Authenticate(_ context.Context, k apikey.Key) (store.Principal, error) {
	if k.Prefix != f.key.Prefix || !k.Matches(f.key.Hash()) {
		return store.Principal{}, store.ErrUnauthorized
	}
	return store.Principal{KeyID: "key-1", OrgID: orgID, OrgName: "Acme", PlanID: f.plan, UserID: "u1", UserEmail: "a@example.com"}, nil
}

func (f *fakeStore) ListDatasets(context.Context, string) ([]store.Dataset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []store.Dataset{}
	for _, d := range f.datasets {
		out = append(out, d)
	}
	return out, nil
}

func (f *fakeStore) GetDataset(_ context.Context, _, id string) (store.Dataset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.datasets {
		if d.ID == id {
			return d, nil
		}
	}
	return store.Dataset{}, store.ErrNotFound
}

func (f *fakeStore) CreateDataset(_ context.Context, in store.NewDataset) (store.Dataset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d, ok := f.datasets[in.Parsed.SHA256]; ok {
		return store.Dataset{}, &store.DuplicateDatasetError{SHA256: d.SHA256, ExistingID: d.ID}
	}
	d := store.Dataset{ID: dsID, OrgID: in.OrgID, Name: in.Parsed.Dataset.Name, IntentCount: len(in.Parsed.Dataset.Intents),
		SHA256: in.Parsed.SHA256, SizeBytes: int64(len(in.Parsed.Canonical)), IsPublic: in.IsPublic}
	f.datasets[d.SHA256] = d
	return d, nil
}

func (f *fakeStore) LeaderboardEntries(context.Context, string, string) ([]leaderboard.Entry, error) {
	return f.entries, nil
}

func (f *fakeStore) GetStrategy(context.Context, string, string) (store.Strategy, error) {
	return store.Strategy{}, store.ErrNotFound
}

func (f *fakeStore) StrategyHistory(context.Context, string, string) ([]store.HistoryEntry, error) {
	return nil, nil
}

func (f *fakeStore) Submit(_ context.Context, in store.SubmitInput) (store.Submission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := billing.CheckRunQuota(in.Plan, f.runs); err != nil {
		return store.Submission{}, err
	}
	f.runs++
	f.submits = append(f.submits, in)
	return store.Submission{ID: "sub-1", Status: "queued", RunID: "run-1"}, nil
}

func (f *fakeStore) GetRun(_ context.Context, _, id string) (store.Run, error) {
	if id != "run-1" {
		return store.Run{}, store.ErrNotFound
	}
	return store.Run{ID: id, Status: store.StatusSucceeded, Scorecard: &store.Scorecard{Metrics: score.Metrics{Strategy: "s", Score: 12.5}}}, nil
}

func (f *fakeStore) CurrentSubscription(context.Context, string) (*store.Subscription, error) {
	return nil, nil
}

func (f *fakeStore) RunsUsed(context.Context, string, billing.Period) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs, nil
}

func (f *fakeStore) UsageInPeriod(context.Context, string, billing.Period) ([]store.UsageCount, error) {
	return []store.UsageCount{{Kind: "run", Quantity: int64(f.runs)}}, nil
}

func (f *fakeStore) ApplySubscriptionUpdate(_ context.Context, u billing.SubscriptionUpdate) (bool, error) {
	f.updates = append(f.updates, u)
	return true, nil
}

var fixedNow = time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)

type harness struct {
	t     *testing.T
	fake  *fakeStore
	h     http.Handler
	token string
	logs  *bytes.Buffer
}

func newHarness(t *testing.T, cfg Config) *harness {
	f := newFake(t)
	logs := &bytes.Buffer{}
	cfg.Store = f
	cfg.Now = func() time.Time { return fixedNow }
	cfg.Logger = slogJSON(logs)
	return &harness{t: t, fake: f, h: New(cfg), token: f.key.String(), logs: logs}
}

func (h *harness) do(method, path string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(method, path, body)
	r.Header.Set("Authorization", "Bearer "+h.token)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return m
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	e, _ := decode(t, w)["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func sample(t *testing.T) []byte {
	b, err := os.ReadFile("../../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAuthRequired(t *testing.T) {
	h := newHarness(t, Config{})
	for _, tok := range []string{"", "garbage", "rr_abcdefgh_" + strings.Repeat("x", 32)} {
		h.token = tok
		w := h.do("GET", "/v1/me", nil)
		if w.Code != http.StatusUnauthorized || errCode(t, w) != "unauthorized" {
			t.Errorf("token %q: got %d %s", tok, w.Code, w.Body)
		}
		if w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("token %q: missing WWW-Authenticate", tok)
		}
	}
}

func TestSecretsNeverLogged(t *testing.T) {
	h := newHarness(t, Config{})
	h.do("GET", "/v1/me?token=abc", nil)
	h.token = h.fake.key.Prefix + "-bad"
	h.do("GET", "/v1/me", nil)
	if strings.Contains(h.logs.String(), h.fake.key.String()) || strings.Contains(h.logs.String(), "token=abc") {
		t.Fatalf("secret in logs: %s", h.logs)
	}
	if !strings.Contains(h.logs.String(), `"request_id"`) {
		t.Fatal("access log missing request_id")
	}
}

func TestRequestIDPropagates(t *testing.T) {
	h := newHarness(t, Config{})
	w := h.do("GET", "/v1/runs/nope", nil, RequestIDHeader, "client-123")
	if w.Header().Get(RequestIDHeader) != "client-123" {
		t.Fatalf("request id header = %q", w.Header().Get(RequestIDHeader))
	}
	if e := decode(t, w)["error"].(map[string]any); e["request_id"] != "client-123" {
		t.Fatalf("error body request_id = %v", e["request_id"])
	}
	w = h.do("GET", "/v1/me", nil, RequestIDHeader, "bad id with spaces")
	if got := w.Header().Get(RequestIDHeader); got == "" || strings.Contains(got, " ") {
		t.Fatalf("malformed client id adopted: %q", got)
	}
}

func TestMeContract(t *testing.T) {
	h := newHarness(t, Config{})
	w := h.do("GET", "/v1/me", nil)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	m := decode(t, w)
	org := m["org"].(map[string]any)
	quota := m["quota"].(map[string]any)
	if org["id"] != orgID || org["name"] != "Acme" || org["plan"] != "free" {
		t.Errorf("org = %v", org)
	}
	if m["user"].(map[string]any)["email"] != "a@example.com" {
		t.Errorf("user = %v", m["user"])
	}
	if quota["runs_used"] != 0.0 || quota["runs_limit"] != 50.0 || quota["period_end"] != "2026-04-01T00:00:00Z" {
		t.Errorf("quota = %v", quota)
	}
}

func TestDatasetUploadAndDedupe(t *testing.T) {
	h := newHarness(t, Config{})
	w := h.do("POST", "/v1/datasets", bytes.NewReader(sample(t)))
	if w.Code != http.StatusCreated {
		t.Fatalf("first upload: %d %s", w.Code, w.Body)
	}
	d := decode(t, w)["dataset"].(map[string]any)
	if d["intent_count"] != 8.0 || len(d["sha256"].(string)) != 64 {
		t.Fatalf("dataset = %v", d)
	}
	// Same content, different formatting: still a duplicate.
	var v any
	_ = json.Unmarshal(sample(t), &v)
	compact, _ := json.Marshal(v)
	w = h.do("POST", "/v1/datasets", bytes.NewReader(compact))
	if w.Code != http.StatusConflict || errCode(t, w) != "duplicate_dataset" {
		t.Fatalf("duplicate: %d %s", w.Code, w.Body)
	}
	if decode(t, w)["error"].(map[string]any)["existing_id"] != dsID {
		t.Fatal("duplicate response missing existing_id")
	}
}

func TestDatasetValidationAndSize(t *testing.T) {
	h := newHarness(t, Config{})
	if w := h.do("POST", "/v1/datasets", strings.NewReader(`{"name":"x","intents":[]}`)); w.Code != 422 {
		t.Fatalf("empty dataset: %d %s", w.Code, w.Body)
	}
	if w := h.do("POST", "/v1/datasets", strings.NewReader(`{`)); w.Code != 422 {
		t.Fatalf("bad JSON: %d", w.Code)
	}
	big := bytes.Repeat([]byte(" "), int(billing.MustLookup("free").MaxDatasetBytes)+1)
	if w := h.do("POST", "/v1/datasets", bytes.NewReader(big)); w.Code != 413 || errCode(t, w) != "dataset_too_large" {
		t.Fatalf("oversize: %d %s", w.Code, w.Body)
	}
}

func TestLeaderboardContract(t *testing.T) {
	h := newHarness(t, Config{})
	h.do("POST", "/v1/datasets", bytes.NewReader(sample(t)))
	h.fake.entries = []leaderboard.Entry{
		{RunID: "r1", StrategyID: "s1", Metrics: score.Metrics{Strategy: "b", Score: 50}},
		{RunID: "r2", StrategyID: "s2", Metrics: score.Metrics{Strategy: "a", Score: 90, LatencyMsP50: 610}},
		{RunID: "r3", StrategyID: "s3", Metrics: score.Metrics{Strategy: "z", Score: 0, MinOutViolations: 2}},
	}
	w := h.do("GET", "/v1/leaderboards/"+dsID, nil)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	m := decode(t, w)
	if m["formula"] != leaderboard.Formula {
		t.Fatal("formula missing")
	}
	if ds := m["dataset"].(map[string]any); ds["id"] != dsID || ds["intent_count"] != 8.0 || len(ds) != 3 {
		t.Fatalf("dataset = %v", ds)
	}
	ranked := m["ranked"].([]any)
	first := ranked[0].(map[string]any)
	want := []string{"rank", "strategy", "score", "fill_rate", "surplus_bps", "latency_p50", "mean_fee_bps",
		"mean_gas_units", "min_out_violations", "shortfall_bps", "run_id", "scored_at"}
	if len(first) != len(want) {
		t.Fatalf("ranked keys = %v", first)
	}
	for _, k := range want {
		if _, ok := first[k]; !ok {
			t.Errorf("ranked entry missing %q", k)
		}
	}
	if first["strategy"] != "a" || first["rank"] != 1.0 || first["latency_p50"] != 610.0 {
		t.Fatalf("first = %v", first)
	}
	if last := ranked[2].(map[string]any); last["score"] != 0.0 || last["min_out_violations"] != 2.0 {
		t.Fatalf("last = %v", last)
	}
	if w := h.do("GET", "/v1/leaderboards/missing", nil); w.Code != 404 {
		t.Fatalf("missing dataset: %d", w.Code)
	}
}

func TestSubmissionValidation(t *testing.T) {
	h := newHarness(t, Config{})
	h.fake.plan = "team" // more requests than the free burst
	cases := map[string]string{
		`{`:                   "invalid_request",
		`{"strategy_id":"x"}`: "invalid_request",
		`{"dataset_id":"d"}`:  "invalid_request",
		`{"dataset_id":"d","strategy_id":"x","strategy":{}}`:                                                     "invalid_request",
		`{"dataset_id":"d","unknown":1,"strategy_id":"x"}`:                                                       "invalid_request",
		`{"dataset_id":"d","strategy":{"name":"bad name","source":{"kind":"builtin","name":"naive"}}}`:           "invalid_request",
		`{"dataset_id":"d","strategy":{"name":"n","source":{"kind":"builtin","name":"nope"}}}`:                   "invalid_source",
		`{"dataset_id":"d","strategy":{"name":"n","source":{"kind":"git","repo":"http://x/y","commit":"abc"}}}`:  "invalid_source",
		`{"dataset_id":"d","strategy":{"name":"n","source":{"kind":"upload","content":"!!!"}}}`:                  "invalid_source",
		`{"dataset_id":"d","strategy":{"name":"n","source":{"kind":"upload","content":"cGFja2FnZSBtYWluCg=="}}}`: "invalid_source",
		`{"dataset_id":"d","strategy":{"name":"n","source":{"kind":"ftp"}}}`:                                     "invalid_source",
	}
	for body, code := range cases {
		w := h.do("POST", "/v1/submissions", strings.NewReader(body), "Content-Type", "application/json")
		if w.Code != 400 || errCode(t, w) != code {
			t.Errorf("%s: got %d %s, want 400 %s", body, w.Code, w.Body, code)
		}
	}
	if w := h.do("POST", "/v1/submissions", strings.NewReader(`{}`), "Content-Type", "text/plain"); w.Code != 415 {
		t.Errorf("text/plain: %d", w.Code)
	}
	if len(h.fake.submits) != 0 {
		t.Fatal("invalid submissions reached the store")
	}
}

func TestSubmissionQuotaEnforced(t *testing.T) {
	h := newHarness(t, Config{})
	body := `{"dataset_id":"` + dsID + `","strategy":{"name":"mine","source":{"kind":"builtin","name":"split"}}}`
	limit := billing.MustLookup("free").RunsPerPeriod
	h.fake.runs = limit - 1
	w := h.do("POST", "/v1/submissions", strings.NewReader(body))
	if w.Code != http.StatusAccepted {
		t.Fatalf("under quota: %d %s", w.Code, w.Body)
	}
	if m := decode(t, w); m["id"] != "sub-1" || m["status"] != "queued" || m["run_id"] != "run-1" || len(m) != 3 {
		t.Fatalf("submission contract: %v", m)
	}
	got := h.fake.submits[0]
	if got.Plan.ID != "free" || !got.Period.End.Equal(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("plan/period passed to store: %+v %+v", got.Plan, got.Period)
	}
	w = h.do("POST", "/v1/submissions", strings.NewReader(body))
	if w.Code != http.StatusPaymentRequired || errCode(t, w) != "quota_exceeded" {
		t.Fatalf("over quota: %d %s", w.Code, w.Body)
	}
}

func TestRunContract(t *testing.T) {
	h := newHarness(t, Config{})
	m := decode(t, h.do("GET", "/v1/runs/run-1", nil))
	if m["id"] != "run-1" || m["status"] != "succeeded" || m["scorecard"].(map[string]any)["score"] != 12.5 {
		t.Fatalf("run = %v", m)
	}
	if _, ok := m["error"]; ok {
		t.Fatal("error present on success")
	}
	if w := h.do("GET", "/v1/runs/other", nil); w.Code != 404 {
		t.Fatalf("missing run: %d", w.Code)
	}
}

func TestRateLimitPerKey(t *testing.T) {
	clock := fixedNow
	h := newHarness(t, Config{Limiter: ratelimit.New(func() time.Time { return clock })})
	burst := billing.MustLookup("free").RateLimitBurst
	for i := 0; i < burst; i++ {
		if w := h.do("GET", "/v1/me", nil); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	w := h.do("GET", "/v1/me", nil)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("over burst: %d", w.Code)
	}
	clock = clock.Add(time.Second)
	if w := h.do("GET", "/v1/me", nil); w.Code != 200 {
		t.Fatalf("after refill: %d", w.Code)
	}
}

func TestHealthAndReadiness(t *testing.T) {
	h := newHarness(t, Config{})
	h.token = ""
	if w := h.do("GET", "/healthz", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := h.do("GET", "/readyz", nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	h.fake.pingErr = errors.New("down")
	if w := h.do("GET", "/readyz", nil); w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestStripeWebhook(t *testing.T) {
	h := newHarness(t, Config{})
	if w := h.do("POST", "/v1/webhooks/stripe", strings.NewReader(`{}`)); w.Code != 503 {
		t.Fatalf("disabled: %d", w.Code)
	}
	cfg := billing.StripeConfig{WebhookSecret: "whsec_test", PriceToPlan: map[string]string{"price_team": "team"}}
	h = newHarness(t, Config{Stripe: cfg})
	ev := `{"id":"evt_1","type":"customer.subscription.updated","created":1773576000,"data":{"object":{"id":"sub_1","customer":"cus_1","status":"active","metadata":{"org_id":"` + orgID + `"},"items":{"data":[{"price":{"id":"price_team"}}]}}}}`
	if w := h.do("POST", "/v1/webhooks/stripe", strings.NewReader(ev), "Stripe-Signature", "t=1,v1=00"); w.Code != 400 || errCode(t, w) != "invalid_signature" {
		t.Fatalf("bad signature: %d %s", w.Code, w.Body)
	}
	sig := billing.SignPayload([]byte(ev), "whsec_test", fixedNow)
	w := h.do("POST", "/v1/webhooks/stripe", strings.NewReader(ev), "Stripe-Signature", sig)
	if w.Code != 200 || decode(t, w)["applied"] != true {
		t.Fatalf("valid event: %d %s", w.Code, w.Body)
	}
	if len(h.fake.updates) != 1 || h.fake.updates[0].PlanID != "team" || h.fake.updates[0].OrgID != orgID {
		t.Fatalf("updates = %+v", h.fake.updates)
	}
	other := `{"id":"evt_2","type":"invoice.paid","created":1,"data":{"object":{}}}`
	w = h.do("POST", "/v1/webhooks/stripe", strings.NewReader(other), "Stripe-Signature", billing.SignPayload([]byte(other), "whsec_test", fixedNow))
	if w.Code != 200 || decode(t, w)["applied"] != false {
		t.Fatalf("ignored event: %d %s", w.Code, w.Body)
	}
}

func TestUnknownRoute(t *testing.T) {
	h := newHarness(t, Config{})
	if w := h.do("GET", "/v2/nothing", nil); w.Code != 404 || errCode(t, w) != "not_found" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
