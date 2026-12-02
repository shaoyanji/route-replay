// Command routereplay scores routing strategies against historical intents.
//
//	routereplay run --dataset testdata/intents.json --out report.md
//	routereplay run --dataset testdata/intents.json --json report.json
//	routereplay demo
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/report"
	"github.com/shaoyanji/route-replay/internal/router"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

const usage = `routereplay — score routing strategies on historical flow

Usage:
  routereplay <command> [flags]

Commands:
  run       Replay a dataset through every reference strategy and score them
  demo      Run the built-in fixture
  validate  Check a dataset file is well formed

Run "routereplay <command> -h" for command flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]

	var err error
	switch cmd {
	case "run":
		err = cmdRun(args)
	case "demo":
		err = cmdDemo(args)
	case "validate":
		err = cmdValidate(args)
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "routereplay: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "routereplay: %v\n", err)
		os.Exit(1)
	}
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	datasetPath := fs.String("dataset", "", "path to the intents JSON file (required)")
	out := fs.String("out", "", "write a markdown report here (default: stdout)")
	jsonOut := fs.String("json", "", "write a JSON leaderboard here")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *datasetPath == "" {
		return fmt.Errorf("-dataset is required")
	}

	d, err := replay.Load(*datasetPath)
	if err != nil {
		return err
	}
	return emit(scoreAll(d), *out, *jsonOut)
}

func cmdDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	out := fs.String("out", "", "write a markdown report here (default: stdout)")
	jsonOut := fs.String("json", "", "write a JSON leaderboard here")
	if err := fs.Parse(args); err != nil {
		return err
	}

	d, err := demoDataset()
	if err != nil {
		return err
	}
	return emit(scoreAll(d), *out, *jsonOut)
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	datasetPath := fs.String("dataset", "", "path to the intents JSON file (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *datasetPath == "" {
		return fmt.Errorf("-dataset is required")
	}
	d, err := replay.Load(*datasetPath)
	if err != nil {
		return err
	}
	fmt.Printf("%s OK — %d intents\n", *datasetPath, len(d.Intents))
	return nil
}

// scoreAll replays every reference strategy and builds the leaderboard.
func scoreAll(d *replay.Dataset) score.Leaderboard {
	results := make(map[string][]replay.Result)
	for _, s := range strategies.All() {
		results[s.Name()] = replay.Run(d, s)
	}
	return score.BuildLeaderboard(d.Name, results)
}

func emit(lb score.Leaderboard, outPath, jsonPath string) error {
	md := report.Markdown(lb)
	if outPath == "" {
		fmt.Print(md)
	} else {
		if dir := filepath.Dir(outPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(outPath, []byte(md), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "wrote %s\n", outPath)
	}

	if jsonPath != "" {
		b, err := report.JSON(lb)
		if err != nil {
			return err
		}
		if err := os.WriteFile(jsonPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "wrote %s\n", jsonPath)
	}

	for _, m := range lb.Ranked {
		fmt.Fprintln(os.Stderr, m.String())
	}
	return nil
}

// demoDataset builds a small deterministic dataset in memory.
func demoDataset() (*replay.Dataset, error) {
	d := &replay.Dataset{
		Name:        "demo: 8 intents across three pairs",
		Description: "Synthetic flow for the built-in demo.",
		Chain:       "ethereum",
		Intents:     demoIntents(),
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return d, nil
}

func demoIntents() []router.Intent {
	usdc := router.Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth := router.Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}
	dai := router.Token{Symbol: "DAI", Address: "0x6B17", Chain: "ethereum", Decimals: 18}

	mk := func(id string, ts int64, in, out router.Token, amtIn, minOut string) router.Intent {
		return router.Intent{
			ID:        id,
			Timestamp: ts,
			Trader:    "0xTrader",
			TokenIn:   in,
			TokenOut:  out,
			AmountIn:  router.Amount{Token: in, Units: amtIn},
			MinOut:    router.Amount{Token: out, Units: minOut},
			Chain:     "ethereum",
		}
	}

	return []router.Intent{
		mk("i-001", 1764000000, usdc, weth, "1000000000", "400000000000000"),
		mk("i-002", 1764000060, weth, usdc, "500000000000000000", "1240000000"),
		mk("i-003", 1764000120, usdc, dai, "2500000000", "2495000000000000000000"),
		mk("i-004", 1764000180, dai, usdc, "1000000000000000000000", "999000000"),
		mk("i-005", 1764000240, usdc, weth, "500000000", "200000000000000"),
		mk("i-006", 1764000300, weth, dai, "100000000000000000", "248000000000000000000"),
		mk("i-007", 1764000360, dai, weth, "500000000000000000000", "200000000000000"),
		mk("i-008", 1764000420, usdc, weth, "2000000000", "800000000000000"),
	}
}
