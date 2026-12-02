package replay

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shaoyanji/route-replay/internal/router"
)

var (
	usdc = router.Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth = router.Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}
)

func mkIntent(id string, ts int64) router.Intent {
	return router.Intent{
		ID:        id,
		Timestamp: ts,
		TokenIn:   usdc,
		TokenOut:  weth,
		AmountIn:  router.Amount{Token: usdc, Units: "1000000000"},
		MinOut:    router.Amount{Token: weth, Units: "400000000000000"},
		Chain:     "ethereum",
	}
}

func writeDataset(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const validDataset = `{
  "name": "test",
  "intents": [
    {"id":"b","timestamp":200,"token_in":{"symbol":"USDC","address":"0xA0b8","chain":"ethereum","decimals":6},
     "token_out":{"symbol":"WETH","address":"0xC02a","chain":"ethereum","decimals":18},
     "amount_in":{"token":{"symbol":"USDC","address":"0xA0b8","chain":"ethereum","decimals":6},"units":"1000000000"},
     "min_out":{"token":{"symbol":"WETH","address":"0xC02a","chain":"ethereum","decimals":18},"units":"400000000000000"}},
    {"id":"a","timestamp":100,"token_in":{"symbol":"USDC","address":"0xA0b8","chain":"ethereum","decimals":6},
     "token_out":{"symbol":"WETH","address":"0xC02a","chain":"ethereum","decimals":18},
     "amount_in":{"token":{"symbol":"USDC","address":"0xA0b8","chain":"ethereum","decimals":6},"units":"1000000000"},
     "min_out":{"token":{"symbol":"WETH","address":"0xC02a","chain":"ethereum","decimals":18},"units":"400000000000000"}}
  ]
}`

func TestLoadValid(t *testing.T) {
	d, err := Load(writeDataset(t, validDataset))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Intents) != 2 {
		t.Fatalf("got %d intents", len(d.Intents))
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load("/nonexistent/x.json"); err == nil {
		t.Error("expected an error")
	}
}

func TestLoadRejectsEmpty(t *testing.T) {
	if _, err := Load(writeDataset(t, `{"name":"x","intents":[]}`)); err == nil {
		t.Error("expected an error for an empty dataset")
	}
}

func TestLoadRejectsDuplicateIDs(t *testing.T) {
	body := `{"name":"x","intents":[
      {"id":"a","token_in":{"address":"0x1"},"token_out":{"address":"0x2"},
       "amount_in":{"token":{"address":"0x1"},"units":"1"},"min_out":{"token":{"address":"0x2"},"units":"1"}},
      {"id":"a","token_in":{"address":"0x1"},"token_out":{"address":"0x2"},
       "amount_in":{"token":{"address":"0x1"},"units":"1"},"min_out":{"token":{"address":"0x2"},"units":"1"}}
    ]}`
	if _, err := Load(writeDataset(t, body)); err == nil {
		t.Error("expected an error for duplicate ids")
	}
}

func TestLoadRejectsSelfSwap(t *testing.T) {
	body := `{"name":"x","intents":[
      {"id":"a","token_in":{"address":"0x1"},"token_out":{"address":"0x1"},
       "amount_in":{"token":{"address":"0x1"},"units":"1"},"min_out":{"token":{"address":"0x1"},"units":"1"}}
    ]}`
	if _, err := Load(writeDataset(t, body)); err == nil {
		t.Error("expected an error for a self-swap")
	}
}

func TestSortedIsDeterministic(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{
		mkIntent("c", 300), mkIntent("a", 100), mkIntent("b", 200),
	}}
	got := d.Sorted()
	want := []string{"a", "b", "c"}
	for i, in := range got {
		if in.ID != want[i] {
			t.Errorf("position %d = %s, want %s", i, in.ID, want[i])
		}
	}
}

func TestSortedBreaksTiesByID(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{
		mkIntent("z", 100), mkIntent("a", 100),
	}}
	got := d.Sorted()
	if got[0].ID != "a" || got[1].ID != "z" {
		t.Errorf("got %s, %s", got[0].ID, got[1].ID)
	}
}

func TestSortedDoesNotMutate(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{mkIntent("b", 200), mkIntent("a", 100)}}
	_ = d.Sorted()
	if d.Intents[0].ID != "b" {
		t.Error("Sorted mutated the dataset")
	}
}

func TestRunProducesOneResultPerIntent(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{mkIntent("a", 100), mkIntent("b", 200)}}
	s := router.Func{StrategyName: "fixed", Fn: func(i router.Intent) (router.Quote, error) {
		return router.Quote{IntentID: i.ID, AmountOut: i.MinOut, Filled: true}, nil
	}}
	rs := Run(d, s)
	if len(rs) != 2 {
		t.Fatalf("got %d results", len(rs))
	}
	if rs[0].Intent.ID != "a" {
		t.Errorf("first result is %s, want a (sorted order)", rs[0].Intent.ID)
	}
}

func TestRunCapturesErrors(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{mkIntent("a", 100)}}
	s := router.Func{StrategyName: "boom", Fn: func(i router.Intent) (router.Quote, error) {
		return router.Quote{}, os.ErrDeadlineExceeded
	}}
	rs := Run(d, s)
	if rs[0].Error == "" {
		t.Error("expected an error to be captured")
	}
	if rs[0].Quote.Filled {
		t.Error("an errored quote must not be marked filled")
	}
}

func TestRunIsReproducible(t *testing.T) {
	d := &Dataset{Intents: []router.Intent{mkIntent("a", 100), mkIntent("b", 200)}}
	s := router.Func{StrategyName: "fixed", Fn: func(i router.Intent) (router.Quote, error) {
		return router.Quote{IntentID: i.ID, AmountOut: i.MinOut, Filled: true}, nil
	}}
	first := Run(d, s)
	second := Run(d, s)
	for i := range first {
		if first[i].Intent.ID != second[i].Intent.ID {
			t.Fatalf("run %d differs between runs", i)
		}
	}
}
