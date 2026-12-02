package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/router"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

func load(t *testing.T) (*replay.Dataset, []byte) {
	t.Helper()
	d, err := replay.Load("../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	return d, raw
}

// The sandbox round trip must score exactly like an in-process replay.
func TestRoundTripMatchesInProcessScore(t *testing.T) {
	d, raw := load(t)
	for _, s := range strategies.All() {
		var buf bytes.Buffer
		if err := Serve(s, bytes.NewReader(raw), &buf); err != nil {
			t.Fatal(err)
		}
		var o Output
		if err := json.Unmarshal(buf.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		res, err := Pair(d, o)
		if err != nil {
			t.Fatal(err)
		}
		got, want := score.Compute(s.Name(), res), score.Compute(s.Name(), replay.Run(d, s))
		if got != want {
			t.Errorf("%s: sandbox %+v != in-process %+v", s.Name(), got, want)
		}
	}
}

func TestPairRejectsWrongCount(t *testing.T) {
	d, _ := load(t)
	if _, err := Pair(d, Output{Answers: []Answer{{}}}); err == nil {
		t.Fatal("expected count mismatch error")
	}
}

// A sandbox cannot rewrite the intent (e.g. lower MinOut) to dodge the
// hard zero: Pair uses the worker's intents.
func TestPairIgnoresEchoedIntent(t *testing.T) {
	d, _ := load(t)
	answers := make([]Answer, len(d.Intents))
	for i, in := range d.Sorted() {
		answers[i] = Answer{Quote: router.Quote{IntentID: in.ID, Filled: true,
			AmountOut: router.Amount{Token: in.TokenOut, Units: "1"}}}
	}
	res, err := Pair(d, Output{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if m := score.Compute("cheat", res); m.MinOutViolations == 0 || m.Score != 0 {
		t.Fatalf("want hard zero, got %+v", m)
	}
}
