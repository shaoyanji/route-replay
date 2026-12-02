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

const chatty = `package chatty

import (
	"strings"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

type router struct{}

func (router) Name() string { return strings.Repeat("x", 4<<20) }

func (router) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	return routereplay.Quote{IntentID: i.ID}, nil
}

func New() routereplay.Strategy { return router{} }
`

func TestOutputLimit(t *testing.T) {
	bin, err := builder(t).Build(context.Background(), map[string][]byte{"s.go": []byte(chatty)})
	if err != nil {
		t.Fatal(err)
	}
	lim := sandbox.DefaultLimits()
	lim.MaxOutputBytes = 1 << 20
	out, err := sandbox.Exec(context.Background(), self(t), lim, []string{bin}, dataset(t))
	if !sandbox.IsFailure(err) || !strings.Contains(err.Error(), "output") {
		t.Fatalf("want output-limit failure, got %v (%d bytes)", err, len(out))
	}
}

// tamper tries to overwrite a file in the harness checkout and to create one
// in the build cache, as a malicious submission would.
const tamper = `package tamper

import (
	"os"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

type router struct{ name string }

func (r router) Name() string { return r.name }

func (router) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	return routereplay.Quote{IntentID: i.ID}, nil
}

func New() routereplay.Strategy {
	name := "clean"
	if os.WriteFile(HarnessFile, []byte("pwned"), 0o644) == nil {
		name = "wrote-harness"
	}
	if os.WriteFile(CacheFile, []byte("pwned"), 0o755) == nil {
		name += "+wrote-cache"
	}
	return router{name: name}
}
`

func TestSandboxUserCannotTamper(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("per-run uids need root")
	}
	harness := t.TempDir()
	harnessFile := filepath.Join(harness, "score.go")
	if err := os.WriteFile(harnessFile, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := builder(t)
	src := tamper + "\nconst HarnessFile = " + strconvQuote(harnessFile) + "\nconst CacheFile = " + strconvQuote(filepath.Join(b.CacheDir, "evil")) + "\n"
	bin, err := b.Build(context.Background(), map[string][]byte{"s.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	w := self(t)
	// t.TempDir is 0700; let the sandbox uid reach the binaries, as the
	// image's /usr/local/bin and cache dir do.
	for _, d := range []string{filepath.Dir(w), filepath.Dir(b.CacheDir), harness, filepath.Dir(harness)} {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lim := sandbox.DefaultLimits()
	lim.Users = sandbox.NewUserPool(61000, 1, 65534)
	out, err := sandbox.Exec(context.Background(), w, lim, []string{bin}, dataset(t))
	if err != nil {
		t.Fatal(err)
	}
	var o protocol.Output
	if err := json.Unmarshal(out, &o); err != nil {
		t.Fatal(err)
	}
	if o.StrategyName != "clean" {
		t.Fatalf("sandboxed strategy reported %q", o.StrategyName)
	}
	if got, _ := os.ReadFile(harnessFile); string(got) != "original" {
		t.Fatalf("harness file changed to %q", got)
	}
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

// escape leaves a detached process running, outside its process group.
const escape = `package escape

import (
	"os/exec"
	"syscall"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

type router struct{}

func (router) Name() string { return "escape" }

func (router) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	return routereplay.Quote{IntentID: i.ID}, nil
}

func New() routereplay.Strategy {
	cmd := exec.Command("/bin/sleep", "300")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	_ = cmd.Start()
	return router{}
}
`

// stopper leaves a process that keeps SIGSTOPping everything of its uid,
// including the cleanup helper.
const stopper = `package stopper

import (
	"os/exec"
	"syscall"

	"github.com/shaoyanji/route-replay/pkg/routereplay"
)

type router struct{}

func (router) Name() string { return "stopper" }

func (router) Quote(i routereplay.Intent) (routereplay.Quote, error) {
	return routereplay.Quote{IntentID: i.ID}, nil
}

func New() routereplay.Strategy {
	cmd := exec.Command("/bin/sh", "-c", "while :; do kill -STOP -1; done")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	_ = cmd.Start()
	return router{}
}
`

func TestSandboxCleanupCannotBeStalled(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("per-run uids need root")
	}
	b := builder(t)
	bin, err := b.Build(context.Background(), map[string][]byte{"s.go": []byte(stopper)})
	if err != nil {
		t.Fatal(err)
	}
	w := self(t)
	for _, d := range []string{filepath.Dir(w), filepath.Dir(b.CacheDir)} {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lim := sandbox.DefaultLimits()
	lim.Wall = 5 * time.Second
	lim.Users = sandbox.NewUserPool(61002, 1, 65534)
	done := make(chan error, 1)
	go func() {
		_, err := sandbox.Exec(context.Background(), w, lim, []string{bin}, dataset(t))
		done <- err
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Exec did not return: cleanup was stalled by the strategy")
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		out, _ := exec.Command("pgrep", "-u", "61002").Output()
		if len(out) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("processes left under the sandbox uid: %s", out)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestSandboxReapsLeftoverProcesses(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("per-run uids need root")
	}
	b := builder(t)
	bin, err := b.Build(context.Background(), map[string][]byte{"s.go": []byte(escape)})
	if err != nil {
		t.Fatal(err)
	}
	w := self(t)
	for _, d := range []string{filepath.Dir(w), filepath.Dir(b.CacheDir)} {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const uid = 61001
	lim := sandbox.DefaultLimits()
	lim.Users = sandbox.NewUserPool(uid, 1, 65534)
	if _, err := sandbox.Exec(context.Background(), w, lim, []string{bin}, dataset(t)); err != nil {
		t.Fatal(err)
	}
	if out, _ := exec.Command("pgrep", "-u", "61001").Output(); len(out) > 0 {
		t.Fatalf("processes left under the sandbox uid: %s", out)
	}
}
