// Command worker is the route-replay replay worker. It claims queued runs
// from Postgres, replays each submission in a resource-limited subprocess,
// scores it with the harness's internal/score package, and writes the
// scorecard and a usage event.
//
// Usage:
//
//	worker                                   # run until SIGTERM
//	worker --once                            # process at most one run
//	worker --dry-run                         # score the oldest queued run, write nothing
//	worker --dry-run --dataset testdata/intents.json --source builtin:split
//	                                         # score offline, no database
//
// Run any number of workers against one database; see services/worker/internal/runner.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shaoyanji/route-replay/db"
	"github.com/shaoyanji/route-replay/internal/strategies"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/datasets"
	"github.com/shaoyanji/route-replay/services/internal/store"
	"github.com/shaoyanji/route-replay/services/worker/internal/runner"
	"github.com/shaoyanji/route-replay/services/worker/internal/sandbox"
	"github.com/shaoyanji/route-replay/services/worker/protocol"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case sandbox.EnterArg:
			err := sandbox.Enter(os.Args[2:])
			fmt.Fprintln(os.Stderr, err)
			os.Exit(126)
		case sandbox.ReapArg:
			if err := sandbox.Reap(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		case runner.BuiltinArg:
			os.Exit(serveBuiltin(os.Args[2:]))
		}
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

// serveBuiltin is the sandboxed side of a builtin strategy.
func serveBuiltin(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: worker builtin-quote <name>")
		return 2
	}
	for _, s := range strategies.All() {
		if s.Name() == args[0] {
			if err := protocol.Serve(s, os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		}
	}
	fmt.Fprintf(os.Stderr, "unknown builtin strategy %q\n", args[0])
	return 2
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func run(args []string) error {
	fs := flag.NewFlagSet("worker", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "score one run and print the scorecard without writing anything")
	once := fs.Bool("once", false, "process at most one run, then exit")
	dataset := fs.String("dataset", "", "with --dry-run: score this dataset file offline instead of a queued run")
	source := fs.String("source", "builtin:naive", "with --dataset: source ref to score")
	name := fs.String("name", "", "with --dataset: strategy name on the scorecard (default: from source)")
	concurrency := fs.Int("concurrency", 1, "runs to execute in parallel in this process")
	poll := fs.Duration("poll", 2*time.Second, "idle poll interval")
	lease := fs.Duration("lease", 2*time.Minute, "run lease; renewed every lease/3 while running")
	attempts := fs.Int("max-attempts", 3, "attempts before a run is failed for good")
	cpu := fs.Duration("cpu", 30*time.Second, "sandbox CPU-time limit")
	memMB := fs.Uint64("memory-mb", 1024, "sandbox address-space limit in MiB")
	wall := fs.Duration("timeout", 60*time.Second, "sandbox wall-clock limit")
	harnessSrc := fs.String("harness-src", envOr("HARNESS_SRC", "."), "harness module checkout used to build submitted strategies")
	cacheDir := fs.String("cache-dir", envOr("BUILD_CACHE_DIR", filepath.Join(os.TempDir(), "rr-strategy-cache")), "built strategy cache")
	uidBase := fs.Uint("sandbox-uid-base", uint(envUint("SANDBOX_UID_BASE", defaultUIDBase())), "first of --concurrency dedicated uids strategies run as (needs root; 0 disables)")
	sandboxGID := fs.Uint("sandbox-gid", uint(envUint("SANDBOX_GID", 65534)), "group strategies run as")
	gitHosts := fs.String("git-hosts", envOr("GIT_ALLOWED_HOSTS", strings.Join(sandbox.DefaultGitHosts, ",")), "comma-separated hosts git sources may be fetched from (* for any public host)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel()}))
	var users *sandbox.UserPool
	switch {
	case *uidBase > 0:
		users = sandbox.NewUserPool(uint32(*uidBase), uint32(max(*concurrency, 1)), uint32(*sandboxGID))
	case os.Geteuid() == 0:
		log.Warn("running as root without --sandbox-uid-base: strategies will run as root")
	default:
		log.Info("strategies run as the worker's own user; run as root with --sandbox-uid-base to isolate them")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	exec := runner.Executor{
		Limits:     sandbox.Limits{CPU: *cpu, MemoryBytes: *memMB << 20, Wall: *wall, MaxOutputBytes: protocol.MaxOutputBytes, Users: users},
		Git:        sandbox.GitPolicy{AllowedHosts: splitList(*gitHosts)},
		Builder:    sandbox.Builder{HarnessSrc: *harnessSrc, CacheDir: *cacheDir, Version: runner.HarnessVersion()},
		GitTimeout: 2 * time.Minute,
	}

	if *dryRun && *dataset != "" {
		return dryRunOffline(ctx, exec, *dataset, *source, *name)
	}

	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)
	exec.Blob = st.Blob

	if *dryRun {
		return dryRunQueued(ctx, st, exec)
	}

	host, _ := os.Hostname()
	reporter := billing.NewUsageReporter(billing.StripeConfigFromEnv(os.Getenv), nil)
	log.Info("worker starting", slog.Int("concurrency", *concurrency), slog.String("harness", runner.HarnessVersion()),
		slog.Bool("stripe_metering", reporter.Enabled()))
	newWorker := func(i int) *runner.Worker {
		return &runner.Worker{Store: st, Exec: exec, Log: log.With(slog.Int("slot", i)),
			Owner: host + "-" + strconv.Itoa(os.Getpid()) + "-" + strconv.Itoa(i),
			Lease: *lease, Attempts: *attempts, Poll: *poll, Reporter: reporter}
	}
	if *once {
		found, err := newWorker(0).ProcessOne(ctx)
		if err == nil && !found {
			log.Info("no queued runs")
		}
		return err
	}
	var wg sync.WaitGroup
	for i := 0; i < max(*concurrency, 1); i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = newWorker(i).Loop(ctx)
		}(i)
	}
	wg.Wait()
	log.Info("worker stopped")
	return nil
}

func dryRunOffline(ctx context.Context, exec runner.Executor, path, source, name string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read dataset: %w", err)
	}
	p, err := datasets.Parse(raw)
	if err != nil {
		return err
	}
	if name == "" {
		name = source
		if len(source) > len("builtin:") && source[:len("builtin:")] == "builtin:" {
			name = source[len("builtin:"):]
		}
	}
	m, err := exec.Score(ctx, p.Canonical, source, name)
	if err != nil {
		return fmt.Errorf("dry run: %w", err)
	}
	return printJSON(map[string]any{"dry_run": true, "dataset_sha256": p.SHA256, "harness_version": runner.HarnessVersion(), "scorecard": m})
}

func dryRunQueued(ctx context.Context, st *store.Store, exec runner.Executor) error {
	c, err := st.PeekRun(ctx)
	if err != nil {
		return err
	}
	if c == nil {
		return printJSON(map[string]any{"dry_run": true, "run": nil})
	}
	_, raw, err := st.DatasetContent(ctx, c.DatasetID)
	if err != nil {
		return fmt.Errorf("load dataset: %w", err)
	}
	m, err := exec.Score(ctx, raw, c.SourceRef, c.StrategyName)
	out := map[string]any{"dry_run": true, "run_id": c.RunID, "strategy": c.StrategyName, "source_ref": c.SourceRef}
	if err != nil {
		if !sandbox.IsFailure(err) {
			return err
		}
		out["error"] = err.Error()
	} else {
		out["scorecard"] = m
	}
	return printJSON(out)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func logLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(envOr("LOG_LEVEL", "info"))); err != nil {
		return slog.LevelInfo
	}
	return l
}

// defaultUIDBase isolates strategies by default when the worker is root.
func defaultUIDBase() uint64 {
	if os.Geteuid() == 0 {
		return 61000
	}
	return 0
}

func envUint(k string, def uint64) uint64 {
	if v, err := strconv.ParseUint(os.Getenv(k), 10, 32); err == nil {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
