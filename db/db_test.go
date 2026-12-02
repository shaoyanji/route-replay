package db

import (
	"context"
	"strings"
	"testing"
)

func TestMigrationsAreContiguousAndPaired(t *testing.T) {
	ms, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) == 0 {
		t.Fatal("no migrations embedded")
	}
	for i, m := range ms {
		if m.Version != i+1 {
			t.Errorf("migration %d has version %d", i, m.Version)
		}
		if strings.TrimSpace(m.Down) == "" {
			t.Errorf("migration %04d_%s has no down file", m.Version, m.Name)
		}
	}
}

func TestInitialSchemaHasLeaderboardIndex(t *testing.T) {
	ms, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ms[0].Up, "ON scorecards (dataset_id, score DESC)") {
		t.Error("leaderboard index (dataset_id, score desc) missing from the initial schema")
	}
}

func TestConnectRejectsEmptyURL(t *testing.T) {
	if _, err := Connect(context.Background(), ""); err != ErrNoDatabaseURL {
		t.Fatalf("got %v, want ErrNoDatabaseURL", err)
	}
}
