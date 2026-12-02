//go:build integration

package sandbox_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shaoyanji/route-replay/services/worker/internal/sandbox"
	"github.com/shaoyanji/route-replay/services/worker/protocol"
)

const midpoint = `package midpoint

import (
	"math/big"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

type router struct{}

func (router) Name() string { return "midpoint" }

func (router) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	n, err := i.MinOut.Big()
	if err != nil {
		return routereplay.Quote{}, err
	}
	n.Add(n, new(big.Int).Div(n, big.NewInt(200)))
	return routereplay.Quote{IntentID: i.ID, Filled: true, AmountOut: routereplay.Amount{Token: i.TokenOut, Units: n.String()},
		Venues: []string{"a"}, GasUnits: 200000, LatencyMs: 300, FeeBps: 10}, nil
}

// New is the entry point the worker calls.
func New() routereplay.Strategy { return router{} }
`

const spin = `package spin

import "github.com/shaoyanji/route-replay/pkg/routereplay"

func New() routereplay.Strategy {
	for {
	}
}
`

const hog = `package hog

import "github.com/shaoyanji/route-replay/pkg/routereplay"

var sink [][]byte

func New() routereplay.Strategy {
	for {
		sink = append(sink, make([]byte, 64<<20))
	}
}
`

// self builds a worker binary for Exec to re-exec into.
func self(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "worker")
	out, err := exec.Command("go", "build", "-o", bin, "github.com/shaoyanji/route-replay/services/worker").CombinedOutput()
	if err != nil {
		t.Fatalf("build worker: %v\n%s", err, out)
	}
	return bin
}

func builder(t *testing.T) sandbox.Builder {
	src, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	return sandbox.Builder{HarnessSrc: src, CacheDir: t.TempDir(), Version: "test"}
}

func dataset(t *testing.T) []byte {
	raw, err := os.ReadFile("../../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestBuildAndRunUpload(t *testing.T) {
	ctx := context.Background()
	bin, err := builder(t).Build(ctx, map[string][]byte{"strategy.go": []byte(midpoint)})
	if err != nil {
		t.Fatal(err)
	}
	out, err := sandbox.Exec(ctx, self(t), sandbox.DefaultLimits(), []string{bin}, dataset(t))
	if err != nil {
		t.Fatal(err)
	}
	var o protocol.Output
	if err := json.Unmarshal(out, &o); err != nil {
		t.Fatal(err)
	}
	if o.StrategyName != "midpoint" || len(o.Answers) != 8 || !o.Answers[0].Quote.Filled {
		t.Fatalf("unexpected output %+v", o)
	}
}

func TestBuildFailureIsSubmissionFailure(t *testing.T) {
	_, err := builder(t).Build(context.Background(), map[string][]byte{"strategy.go": []byte("package x\nfunc New() int { return \"\" }\n")})
	if !sandbox.IsFailure(err) {
		t.Fatalf("want Failure, got %v", err)
	}
}

func TestLimits(t *testing.T) {
	b, w := builder(t), self(t)
	cases := []struct {
		name, src, want string
		lim             sandbox.Limits
	}{
		{"wall", spin, "wall-clock", sandbox.Limits{CPU: time.Minute, MemoryBytes: 1 << 30, Wall: 2 * time.Second, MaxOutputBytes: 1 << 20}},
		{"cpu", spin, "CPU", sandbox.Limits{CPU: time.Second, MemoryBytes: 1 << 30, Wall: 30 * time.Second, MaxOutputBytes: 1 << 20}},
		{"memory", hog, "failed", sandbox.Limits{CPU: time.Minute, MemoryBytes: 512 << 20, Wall: 30 * time.Second, MaxOutputBytes: 1 << 20}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bin, err := b.Build(context.Background(), map[string][]byte{"s.go": []byte(c.src)})
			if err != nil {
				t.Fatal(err)
			}
			_, err = sandbox.Exec(context.Background(), w, c.lim, []string{bin}, dataset(t))
			if !sandbox.IsFailure(err) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want failure mentioning %q, got %v", c.want, err)
			}
		})
	}
}
