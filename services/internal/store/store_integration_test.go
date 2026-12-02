//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/services/internal/apikey"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/datasets"
	"github.com/shaoyanji/route-replay/services/internal/leaderboard"
	"github.com/shaoyanji/route-replay/services/internal/sourceref"
	"github.com/shaoyanji/route-replay/services/internal/store"
	"github.com/shaoyanji/route-replay/services/internal/store/storetest"
)

var ctx = context.Background()

func parsed(t *testing.T, mutate func(map[string]any)) *datasets.Parsed {
	t.Helper()
	raw, err := os.ReadFile("../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		mutate(m)
		raw, _ = json.Marshal(m)
	}
	p, err := datasets.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type fixture struct {
	st         *store.Store
	orgA, orgB string
	userA      string
	ds         store.Dataset
}

func setup(t *testing.T) fixture {
	st, _ := storetest.New(t)
	var f fixture
	var err error
	f.st = st
	if f.orgA, err = st.EnsureOrg(ctx, "a", "Org A", "free"); err != nil {
		t.Fatal(err)
	}
	if f.orgB, err = st.EnsureOrg(ctx, "b", "Org B", "free"); err != nil {
		t.Fatal(err)
	}
	if f.userA, err = st.EnsureUser(ctx, "a@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureMembership(ctx, f.orgA, f.userA, "owner"); err != nil {
		t.Fatal(err)
	}
	if f.ds, err = st.CreateDataset(ctx, store.NewDataset{OrgID: f.orgA, UserID: f.userA, Parsed: parsed(t, nil)}); err != nil {
		t.Fatal(err)
	}
	return f
}

func builtin(t *testing.T, name string) *store.NewStrategy {
	ref, err := sourceref.NewBuiltin(name)
	if err != nil {
		t.Fatal(err)
	}
	return &store.NewStrategy{Name: name, Ref: ref}
}

func (f fixture) submit(t *testing.T, org, name string, plan string) (store.Submission, error) {
	return f.st.Submit(ctx, store.SubmitInput{OrgID: org, DatasetID: f.ds.ID, Strategy: builtin(t, name),
		Plan: billing.MustLookup(plan), Period: billing.CalendarMonth(time.Now())})
}

func TestAuthenticate(t *testing.T) {
	f := setup(t)
	k, _ := apikey.Generate()
	id, err := f.st.CreateAPIKey(ctx, f.orgA, f.userA, "ci", k)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.st.Authenticate(ctx, k)
	if err != nil || p.OrgID != f.orgA || p.UserEmail != "a@example.com" || p.PlanID != "free" || p.KeyID != id {
		t.Fatalf("principal %+v, %v", p, err)
	}
	other, _ := apikey.Generate()
	forged, _ := apikey.Parse("rr_" + k.Prefix + "_" + other.String()[len(other.String())-32:])
	if _, err := f.st.Authenticate(ctx, forged); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("forged secret: %v", err)
	}
	if err := f.st.RevokeAPIKey(ctx, f.orgB, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-org revoke: %v", err)
	}
	if err := f.st.RevokeAPIKey(ctx, f.orgA, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Authenticate(ctx, k); !errors.Is(err, store.ErrUnauthorized) {
		t.Fatalf("revoked: %v", err)
	}
}

func TestDatasetDedupeAndScoping(t *testing.T) {
	f := setup(t)
	if f.ds.SHA256 == "" || f.ds.IntentCount != 8 || f.ds.WindowFrom == nil {
		t.Fatalf("dataset %+v", f.ds)
	}
	// Org A's upload is private, so org B's identical upload must succeed:
	// a conflict would reveal that org A holds this content.
	copyB, err := f.st.CreateDataset(ctx, store.NewDataset{OrgID: f.orgB, Parsed: parsed(t, nil)})
	if err != nil || copyB.ID == f.ds.ID || copyB.SHA256 != f.ds.SHA256 {
		t.Fatalf("cross-org private upload: %+v %v", copyB, err)
	}
	var dup *store.DuplicateDatasetError
	_, err = f.st.CreateDataset(ctx, store.NewDataset{OrgID: f.orgA, Parsed: parsed(t, nil)})
	if !errors.As(err, &dup) || dup.ExistingID != f.ds.ID {
		t.Fatalf("same-org duplicate: %v", err)
	}
	if _, err := f.st.GetDataset(ctx, f.orgA, copyB.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("org A read org B's private copy: %v", err)
	}
	if _, err := f.st.GetDataset(ctx, f.orgB, f.ds.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("org B read org A private dataset: %v", err)
	}
	if list, _ := f.st.ListDatasets(ctx, f.orgB); len(list) != 1 || list[0].ID != copyB.ID {
		t.Fatalf("org B lists %+v", list)
	}
	other := func(m map[string]any) { m["intents"] = m["intents"].([]any)[:4] }
	pub, err := f.st.CreateDataset(ctx, store.NewDataset{OrgID: f.orgA, IsPublic: true, Parsed: parsed(t, other)})
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := f.st.ListDatasets(ctx, f.orgB); len(list) != 2 {
		t.Fatalf("public dataset not visible to org B: %+v", list)
	}
	// A visible public dataset is a duplicate for everyone, with its id.
	_, err = f.st.CreateDataset(ctx, store.NewDataset{OrgID: f.orgB, Parsed: parsed(t, other)})
	if !errors.As(err, &dup) || dup.ExistingID != pub.ID {
		t.Fatalf("duplicate of public dataset: %v", err)
	}
	_, content, err := f.st.DatasetContent(ctx, f.ds.ID)
	if err != nil || string(content) != string(parsed(t, nil).Canonical) {
		t.Fatalf("content round trip: %v", err)
	}
	if _, err := f.st.GetDataset(ctx, f.orgA, "not-a-uuid"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("malformed id: %v", err)
	}
}

func TestQuotaIsExactUnderConcurrency(t *testing.T) {
	f := setup(t)
	limit := billing.MustLookup("free").RunsPerPeriod
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, over := 0, 0
	for i := 0; i < limit+10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.submit(t, f.orgA, "naive", "free")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, billing.ErrQuotaExceeded):
				over++
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok != limit || over != 10 {
		t.Fatalf("ok=%d over=%d, want %d and 10", ok, over, limit)
	}
	used, _ := f.st.RunsUsed(ctx, f.orgA, billing.CalendarMonth(time.Now()))
	if used != limit {
		t.Fatalf("runs used = %d", used)
	}
}

func TestStrategyNameConflict(t *testing.T) {
	f := setup(t)
	if _, err := f.submit(t, f.orgA, "naive", "team"); err != nil {
		t.Fatal(err)
	}
	ref, _ := sourceref.NewBuiltin("split")
	_, err := f.st.Submit(ctx, store.SubmitInput{OrgID: f.orgA, DatasetID: f.ds.ID, Strategy: &store.NewStrategy{Name: "naive", Ref: ref},
		Plan: billing.MustLookup("team"), Period: billing.CalendarMonth(time.Now())})
	if !errors.Is(err, store.ErrStrategyConflict) {
		t.Fatalf("got %v", err)
	}
	if _, err := f.submit(t, f.orgB, "naive", "team"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("org B submitted against org A's private dataset: %v", err)
	}
}

func metrics(name string, s float64) score.Metrics {
	return score.Metrics{Strategy: name, Score: s, Intents: 8, Filled: 8, FillRate: 1, LatencyMsP50: 400}
}

func TestWorkerLifecycleAndLeaderboard(t *testing.T) {
	f := setup(t)
	names := sourceref.BuiltinNames()
	for _, n := range names {
		if _, err := f.submit(t, f.orgA, n, "team"); err != nil {
			t.Fatal(err)
		}
	}
	// N workers claim concurrently; each run goes to exactly one.
	claimed := make(chan *store.ClaimedRun, len(names)+5)
	var wg sync.WaitGroup
	for i := 0; i < len(names)+5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := f.st.ClaimRun(ctx, "w"+string(rune('a'+i)), time.Minute, 3)
			if err != nil {
				t.Error(err)
			}
			claimed <- c
		}(i)
	}
	wg.Wait()
	close(claimed)
	seen := map[string]*store.ClaimedRun{}
	for c := range claimed {
		if c == nil {
			continue
		}
		if seen[c.RunID] != nil {
			t.Fatalf("run %s claimed twice", c.RunID)
		}
		seen[c.RunID] = c
	}
	if len(seen) != len(names) {
		t.Fatalf("claimed %d runs, want %d", len(seen), len(names))
	}
	// Finish them; ownerOf finds which worker holds each lease.
	scores := map[string]float64{"naive": 59.05, "greedy": 67.75, "split": 77.13, "flaky": 48.19, "slippage": 0}
	for id, c := range seen {
		owner := ownerOf(t, f.st, id)
		if err := f.st.ExtendLease(ctx, "intruder", id, time.Minute); !errors.Is(err, store.ErrLeaseLost) {
			t.Fatalf("intruder extended lease: %v", err)
		}
		m := metrics(c.StrategyName, scores[c.StrategyName])
		if c.StrategyName == "slippage" {
			m.MinOutViolations = 8
		}
		sc := store.Scorecard{DatasetID: c.DatasetID, StrategyID: c.StrategyID, Metrics: m}
		if err := f.st.CompleteRun(ctx, owner, id, "test", sc); err != nil {
			t.Fatal(err)
		}
		if err := f.st.CompleteRun(ctx, owner, id, "test", sc); !errors.Is(err, store.ErrLeaseLost) {
			t.Fatalf("second completion: %v", err)
		}
	}
	usage, _ := f.st.UsageInPeriod(ctx, f.orgA, billing.CalendarMonth(time.Now()))
	if len(usage) != 1 || usage[0].Quantity != int64(len(names)) {
		t.Fatalf("usage = %+v", usage)
	}

	entries, err := f.st.LeaderboardEntries(ctx, f.orgA, f.ds.ID)
	if err != nil {
		t.Fatal(err)
	}
	ranked := leaderboard.Rank(entries)
	want := []string{"split", "greedy", "naive", "flaky", "slippage"}
	for i, r := range ranked {
		if r.Metrics.Strategy != want[i] || r.Rank != i+1 {
			t.Fatalf("rank %d = %s, want %s", i+1, r.Metrics.Strategy, want[i])
		}
	}
	if got, _ := f.st.LeaderboardEntries(ctx, f.orgB, f.ds.ID); len(got) != 0 {
		t.Fatal("org B sees org A's private strategies")
	}

	// A newer run of the same strategy replaces its leaderboard entry.
	run, _ := f.st.GetRun(ctx, f.orgA, firstRunOf(seen, "naive"))
	if run.Status != store.StatusSucceeded || run.Scorecard == nil || run.Scorecard.Metrics.Score != 59.05 {
		t.Fatalf("run = %+v", run)
	}
	if _, err := f.st.GetRun(ctx, f.orgB, run.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("org B read org A's run")
	}
	strat, _ := f.st.StrategyByName(ctx, f.orgA, "naive")
	if _, err := f.st.Submit(ctx, store.SubmitInput{OrgID: f.orgA, DatasetID: f.ds.ID, StrategyID: strat.ID,
		Plan: billing.MustLookup("team"), Period: billing.CalendarMonth(time.Now())}); err != nil {
		t.Fatal(err)
	}
	c, _ := f.st.ClaimRun(ctx, "w2", time.Minute, 3)
	if err := f.st.CompleteRun(ctx, "w2", c.RunID, "test", store.Scorecard{DatasetID: c.DatasetID, StrategyID: c.StrategyID, Metrics: metrics("naive", 99)}); err != nil {
		t.Fatal(err)
	}
	entries, _ = f.st.LeaderboardEntries(ctx, f.orgA, f.ds.ID)
	if r := leaderboard.Rank(entries); len(r) != len(names) || r[0].Metrics.Strategy != "naive" || r[0].RunID != c.RunID {
		t.Fatalf("latest run not on leaderboard: %+v", r[0])
	}
	hist, _ := f.st.StrategyHistory(ctx, f.orgA, strat.ID)
	if len(hist) != 2 || hist[0].RunID != c.RunID {
		t.Fatalf("history = %+v", hist)
	}
}

func TestHardZeroIsEnforcedBySchema(t *testing.T) {
	f := setup(t)
	if _, err := f.submit(t, f.orgA, "slippage", "team"); err != nil {
		t.Fatal(err)
	}
	c, _ := f.st.ClaimRun(ctx, "w", time.Minute, 3)
	m := metrics("slippage", 42)
	m.MinOutViolations = 1
	err := f.st.CompleteRun(ctx, "w", c.RunID, "test", store.Scorecard{DatasetID: c.DatasetID, StrategyID: c.StrategyID, Metrics: m})
	if err == nil {
		t.Fatal("schema accepted a non-zero score with a MinOut violation")
	}
}

func TestFailuresRetryAndReap(t *testing.T) {
	f := setup(t)
	if _, err := f.submit(t, f.orgA, "naive", "team"); err != nil {
		t.Fatal(err)
	}
	c, _ := f.st.ClaimRun(ctx, "w1", time.Minute, 2)
	if err := f.st.FailRun(ctx, "w1", c.RunID, "test", "db blip", true, 2); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.st.GetRun(ctx, f.orgA, c.RunID); r.Status != store.StatusQueued {
		t.Fatalf("retryable failure not requeued: %s", r.Status)
	}
	// Second attempt: lease expires (worker died), and attempts are spent.
	c, _ = f.st.ClaimRun(ctx, "w2", time.Millisecond, 2)
	if c == nil || c.Attempts != 2 {
		t.Fatalf("second claim: %+v", c)
	}
	time.Sleep(20 * time.Millisecond)
	if again, _ := f.st.ClaimRun(ctx, "w3", time.Minute, 2); again != nil {
		t.Fatal("claimed a run with no attempts left")
	}
	if n, err := f.st.ReapAbandoned(ctx, 2); err != nil || n != 1 {
		t.Fatalf("reap = %d, %v", n, err)
	}
	r, _ := f.st.GetRun(ctx, f.orgA, c.RunID)
	if r.Status != store.StatusFailed || r.Error == "" {
		t.Fatalf("run after reap = %+v", r)
	}
	if err := f.st.CompleteRun(ctx, "w2", c.RunID, "test", store.Scorecard{}); !errors.Is(err, store.ErrLeaseLost) {
		t.Fatalf("late completion after reap: %v", err)
	}
}

func TestExpiredLeaseIsReclaimed(t *testing.T) {
	f := setup(t)
	if _, err := f.submit(t, f.orgA, "naive", "team"); err != nil {
		t.Fatal(err)
	}
	c1, _ := f.st.ClaimRun(ctx, "dead", time.Millisecond, 3)
	time.Sleep(20 * time.Millisecond)
	c2, err := f.st.ClaimRun(ctx, "alive", time.Minute, 3)
	if err != nil || c2 == nil || c2.RunID != c1.RunID {
		t.Fatalf("reclaim: %+v %v", c2, err)
	}
	sc := store.Scorecard{DatasetID: c2.DatasetID, StrategyID: c2.StrategyID, Metrics: metrics("naive", 1)}
	if err := f.st.CompleteRun(ctx, "dead", c1.RunID, "test", sc); !errors.Is(err, store.ErrLeaseLost) {
		t.Fatalf("stale worker completed: %v", err)
	}
	if err := f.st.CompleteRun(ctx, "alive", c2.RunID, "test", sc); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionSync(t *testing.T) {
	f := setup(t)
	start, end := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC)
	u := billing.SubscriptionUpdate{EventID: "evt_1", EventType: "customer.subscription.created", EventCreated: start,
		SubscriptionID: "sub_1", CustomerID: "cus_1", OrgID: f.orgA, Status: "active", PlanID: "team", PeriodStart: &start, PeriodEnd: &end}
	if ok, err := f.st.ApplySubscriptionUpdate(ctx, u); !ok || err != nil {
		t.Fatalf("apply: %v %v", ok, err)
	}
	if ok, _ := f.st.ApplySubscriptionUpdate(ctx, u); ok {
		t.Fatal("replayed event applied twice")
	}
	stale := u
	stale.EventID, stale.EventCreated, stale.PlanID = "evt_0", start.Add(-time.Hour), "free"
	if ok, _ := f.st.ApplySubscriptionUpdate(ctx, stale); ok {
		t.Fatal("out-of-order event applied")
	}
	sub, _ := f.st.CurrentSubscription(ctx, f.orgA)
	if sub == nil || sub.PlanID != "team" || !sub.CurrentPeriodEnd.Equal(end) {
		t.Fatalf("subscription = %+v", sub)
	}
	// Later events find the org by customer id alone.
	del := u
	del.EventID, del.EventType, del.EventCreated, del.OrgID, del.Status, del.PlanID = "evt_2", "customer.subscription.deleted", end, "", "canceled", "free"
	if ok, err := f.st.ApplySubscriptionUpdate(ctx, del); !ok || err != nil {
		t.Fatalf("delete: %v %v", ok, err)
	}
	k, _ := apikey.Generate()
	_, _ = f.st.CreateAPIKey(ctx, f.orgA, f.userA, "x", k)
	if p, _ := f.st.Authenticate(ctx, k); p.PlanID != "free" {
		t.Fatalf("plan after cancel = %s", p.PlanID)
	}
	unknown := u
	unknown.EventID, unknown.OrgID, unknown.CustomerID = "evt_3", "", "cus_other"
	if _, err := f.st.ApplySubscriptionUpdate(ctx, unknown); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown customer: %v", err)
	}
}

func TestPlansTableMatchesCode(t *testing.T) {
	f := setup(t)
	rows, err := f.st.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	code := billing.Plans()
	if len(rows) != len(code) {
		t.Fatalf("plans table has %d rows, code %d", len(rows), len(code))
	}
	for i := range code {
		if rows[i] != code[i] {
			t.Errorf("plan %d: table %+v, code %+v", i, rows[i], code[i])
		}
	}
}

func ownerOf(t *testing.T, st *store.Store, runID string) string {
	t.Helper()
	for i := 0; i < 26; i++ {
		o := "w" + string(rune('a'+i))
		if st.ExtendLease(ctx, o, runID, time.Minute) == nil {
			return o
		}
	}
	t.Fatalf("no owner for %s", runID)
	return ""
}

func firstRunOf(seen map[string]*store.ClaimedRun, name string) string {
	for id, c := range seen {
		if c.StrategyName == name {
			return id
		}
	}
	return ""
}
