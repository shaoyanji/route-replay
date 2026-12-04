//go:build integration

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
	"github.com/shaoyanji/route-replay/services/api/internal/server"
	"github.com/shaoyanji/route-replay/services/internal/apikey"
	"github.com/shaoyanji/route-replay/services/internal/store"
	"github.com/shaoyanji/route-replay/services/internal/store/storetest"
)

// TestAPIEndToEnd drives the real handler against a real Postgres: upload a
// dataset, submit a strategy, play the worker's part through the store, and
// read the result back through every contract endpoint.
func TestAPIEndToEnd(t *testing.T) {
	st, _ := storetest.New(t)
	ctx := context.Background()
	org, _ := st.EnsureOrg(ctx, "acme", "Acme", "team")
	user, _ := st.EnsureUser(ctx, "dev@acme.test")
	_ = st.EnsureMembership(ctx, org, user, "owner")
	key, _ := apikey.Generate()
	if _, err := st.CreateAPIKey(ctx, org, user, "test", key); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.New(server.Config{Store: st}))
	defer srv.Close()

	call := func(method, path string, body []byte, want int) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key.String())
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, raw)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return m
	}

	raw, _ := os.ReadFile("../../../../testdata/intents.json")
	ds := call("POST", "/v1/datasets", raw, 201)["dataset"].(map[string]any)
	dsID := ds["id"].(string)
	call("POST", "/v1/datasets", raw, 409)
	if list := call("GET", "/v1/datasets", nil, 200)["datasets"].([]any); len(list) != 1 {
		t.Fatalf("datasets = %v", list)
	}

	sub := call("POST", "/v1/submissions", []byte(`{"dataset_id":"`+dsID+`","strategy":{"name":"mine","source":{"kind":"builtin","name":"split"}}}`), 202)
	runID := sub["run_id"].(string)
	if r := call("GET", "/v1/runs/"+runID, nil, 200); r["status"] != "queued" || r["scorecard"] != nil {
		t.Fatalf("queued run = %v", r)
	}

	// Worker's part, in-process: same replay and score the sandbox produces.
	c, err := st.ClaimRun(ctx, "test-worker", time.Minute, 3)
	if err != nil || c == nil || c.RunID != runID {
		t.Fatalf("claim: %+v %v", c, err)
	}
	d, err := replay.Load("../../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	m := score.Compute(c.StrategyName, replay.Run(d, strategies.Split{SurplusBps: 60}))
	if err := st.CompleteRun(ctx, "test-worker", runID, "test", store.Scorecard{DatasetID: c.DatasetID, StrategyID: c.StrategyID, Metrics: m}); err != nil {
		t.Fatal(err)
	}

	run := call("GET", "/v1/runs/"+runID, nil, 200)
	if run["status"] != "succeeded" || run["scorecard"].(map[string]any)["score"] != m.Score {
		t.Fatalf("run = %v", run)
	}
	lb := call("GET", "/v1/leaderboards/"+dsID, nil, 200)
	ranked := lb["ranked"].([]any)
	if len(ranked) != 1 || ranked[0].(map[string]any)["strategy"] != "mine" || ranked[0].(map[string]any)["run_id"] != runID {
		t.Fatalf("leaderboard = %v", lb)
	}
	hist := call("GET", "/v1/strategies/"+c.StrategyID, nil, 200)["history"].([]any)
	if len(hist) != 1 {
		t.Fatalf("history = %v", hist)
	}
	me := call("GET", "/v1/me", nil, 200)
	if q := me["quota"].(map[string]any); q["runs_used"] != 1.0 || q["runs_limit"] != 2000.0 {
		t.Fatalf("quota = %v", q)
	}
	if u := call("GET", "/v1/me/usage", nil, 200); u["metered"].([]any)[0].(map[string]any)["quantity"] != 1.0 {
		t.Fatalf("usage = %v", u)
	}
}
