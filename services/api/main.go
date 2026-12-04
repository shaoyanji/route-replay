// Command api is the route-replay HTTP API server.
//
// Usage:
//
//	api [serve]                 # serve on $ADDR (default :8080)
//	api migrate up|down|status  # apply or inspect db/migrations
//	api seed                    # create the demo org, key, dataset and baseline runs
//
// Configuration is environment only: DATABASE_URL (required), ADDR,
// LOG_LEVEL, and the optional STRIPE_* variables (see
// services/internal/billing). Nothing secret is ever logged.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shaoyanji/route-replay/db"
	"github.com/shaoyanji/route-replay/services/api/internal/seed"
	"github.com/shaoyanji/route-replay/services/api/internal/server"
	"github.com/shaoyanji/route-replay/services/internal/billing"
	"github.com/shaoyanji/route-replay/services/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel()}))
	if err := run(os.Args[1:], log); err != nil {
		log.Error("fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(args []string, log *slog.Logger) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	switch cmd {
	case "serve":
		return serve(ctx, log, store.New(pool))
	case "migrate":
		return migrate(ctx, log, pool, args)
	case "seed":
		fs := flag.NewFlagSet("seed", flag.ContinueOnError)
		dataset := fs.String("dataset", envOr("SEED_DATASET", "testdata/intents.json"), "dataset file to publish")
		if err := fs.Parse(args); err != nil {
			return err
		}
		res, err := seed.Run(ctx, store.New(pool), seed.Options{DatasetPath: *dataset, DemoKey: os.Getenv("DEMO_API_KEY")})
		if err != nil {
			return err
		}
		log.Info("seeded", slog.String("demo_org_id", res.DemoOrgID), slog.String("dataset_id", res.DatasetID),
			slog.Int("runs_enqueued", res.RunsEnqueued), slog.String("demo_key", res.DemoKeyRedacted))
		return nil
	default:
		return fmt.Errorf("unknown command %q (want serve, migrate or seed)", cmd)
	}
}

func migrate(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, args []string) error {
	dir := "up"
	if len(args) > 0 {
		dir = args[0]
	}
	switch dir {
	case "up":
		applied, err := db.Up(ctx, pool)
		if err != nil {
			return err
		}
		log.Info("migrations applied", slog.Any("versions", applied))
	case "down":
		v, err := db.Down(ctx, pool)
		if err != nil {
			return err
		}
		log.Info("migration reverted", slog.Int("version", v))
	case "status":
		cur, pending, err := db.Status(ctx, pool)
		if err != nil {
			return err
		}
		log.Info("migration status", slog.Int("current", cur), slog.Int("pending", pending))
	default:
		return fmt.Errorf("unknown migrate direction %q (want up, down or status)", dir)
	}
	return nil
}

func serve(ctx context.Context, log *slog.Logger, st *store.Store) error {
	stripe := billing.StripeConfigFromEnv(os.Getenv)
	srv := &http.Server{
		Addr:              envOr("ADDR", ":8080"),
		Handler:           server.New(server.Config{Store: st, Logger: log, Stripe: stripe}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("api listening", slog.String("addr", srv.Addr), slog.Bool("stripe_webhooks", stripe.WebhookEnabled()))
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func logLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(envOr("LOG_LEVEL", "info"))); err != nil {
		return slog.LevelInfo
	}
	return l
}
