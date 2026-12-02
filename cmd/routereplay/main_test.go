package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/report"
	"github.com/shaoyanji/route-replay/internal/score"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

// repoDataset is the committed sample dataset, relative to cmd/routereplay.
const repoDataset = "../../testdata/intents.json"

func TestDemoDatasetIsValid(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatalf("demo dataset invalid: %v", err)
	}
	if len(d.Intents) != 8 {
		t.Errorf("want 8 demo intents, got %d", len(d.Intents))
	}
}

func TestDemoDatasetIsDeterministic(t *testing.T) {
	a, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	b, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	for i := range a.Intents {
		if a.Intents[i].ID != b.Intents[i].ID || a.Intents[i].MinOut.Units != b.Intents[i].MinOut.Units {
			t.Fatalf("demo dataset is not stable at index %d", i)
		}
	}
}

func TestScoreAllCoversEveryStrategy(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	lb := scoreAll(d, strategies.All())
	if len(lb.Ranked) != len(strategies.All()) {
		t.Fatalf("want %d ranked, got %d", len(strategies.All()), len(lb.Ranked))
	}
	if lb.Intents != 8 {
		t.Errorf("want 8 intents, got %d", lb.Intents)
	}
}

func TestScoreAllIsReproducible(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	first := scoreAll(d, strategies.All())
	second := scoreAll(d, strategies.All())

	for i := range first.Ranked {
		if first.Ranked[i].Strategy != second.Ranked[i].Strategy {
			t.Fatalf("rank %d differs: %s vs %s", i, first.Ranked[i].Strategy, second.Ranked[i].Strategy)
		}
		if first.Ranked[i].Score != second.Ranked[i].Score {
			t.Fatalf("%s score differs: %v vs %v", first.Ranked[i].Strategy, first.Ranked[i].Score, second.Ranked[i].Score)
		}
	}
}

func TestSelectStrategiesAll(t *testing.T) {
	got, err := selectStrategies("")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(strategies.All()) {
		t.Errorf("empty filter should select all, got %d", len(got))
	}
}

func TestSelectStrategiesSubset(t *testing.T) {
	got, err := selectStrategies(" naive , split ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2, got %d", len(got))
	}
	if got[0].Name() != "naive" || got[1].Name() != "split" {
		t.Errorf("want naive,split in reference order, got %s,%s", got[0].Name(), got[1].Name())
	}
}

func TestSelectStrategiesUnknown(t *testing.T) {
	_, err := selectStrategies("naive,nope")
	if err == nil {
		t.Fatal("want an error for an unknown strategy")
	}
	if !strings.Contains(err.Error(), "nope") {
		t.Errorf("error should name the unknown strategy: %v", err)
	}
}

func TestWriteFileCreatesParentDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "deep", "out.md")

	if err := writeFile(path, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Errorf("want hello, got %q", b)
	}
}

func TestLoadLeaderboardRoundTrip(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	lb := scoreAll(d, strategies.All())

	b, err := report.JSON(lb)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := loadLeaderboard(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ranked) != len(lb.Ranked) {
		t.Fatalf("want %d ranked, got %d", len(lb.Ranked), len(got.Ranked))
	}
	if got.Ranked[0].Strategy != lb.Ranked[0].Strategy {
		t.Errorf("top strategy changed: %s vs %s", got.Ranked[0].Strategy, lb.Ranked[0].Strategy)
	}
}

func TestLoadLeaderboardMissingFile(t *testing.T) {
	if _, err := loadLeaderboard(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("want an error for a missing file")
	}
}

func TestEmitWritesBothFormats(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	lb := scoreAll(d, strategies.All())

	dir := t.TempDir()
	mdPath := filepath.Join(dir, "report.md")
	jsonPath := filepath.Join(dir, "report.json")

	if err := emit(lb, mdPath, jsonPath); err != nil {
		t.Fatal(err)
	}

	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "## Leaderboard") {
		t.Error("markdown report missing leaderboard")
	}

	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed score.Leaderboard
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json report is not valid JSON: %v", err)
	}
	if parsed.Dataset != lb.Dataset {
		t.Errorf("dataset: want %q, got %q", lb.Dataset, parsed.Dataset)
	}
}

func TestCommittedDatasetLoads(t *testing.T) {
	d, err := replay.Load(repoDataset)
	if err != nil {
		t.Fatalf("committed dataset does not load: %v", err)
	}
	if len(d.Intents) == 0 {
		t.Fatal("committed dataset is empty")
	}
}

// TestDemoScoresAreStable pins the demo leaderboard. If a scoring change moves
// these numbers, that is a deliberate decision and this test should be updated
// with it — never silently.
func TestDemoScoresAreStable(t *testing.T) {
	d, err := demoDataset()
	if err != nil {
		t.Fatal(err)
	}
	lb := scoreAll(d, strategies.All())

	want := map[string]float64{
		"split":    77.13,
		"greedy":   67.75,
		"naive":    59.05,
		"flaky":    48.19,
		"slippage": 0,
	}
	for _, m := range lb.Ranked {
		expected, ok := want[m.Strategy]
		if !ok {
			t.Fatalf("unexpected strategy %q in leaderboard", m.Strategy)
		}
		if m.Score != expected {
			t.Errorf("%s: want score %.2f, got %.2f", m.Strategy, expected, m.Score)
		}
	}
}
