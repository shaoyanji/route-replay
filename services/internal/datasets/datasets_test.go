package datasets

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func sample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseCommittedDataset(t *testing.T) {
	p, err := Parse(sample(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Dataset.Intents) != 8 || p.Dataset.Chain != "ethereum" || p.WindowFrom == nil || p.WindowTo == nil {
		t.Fatalf("parsed = %+v", p.Dataset)
	}
	if len(p.SHA256) != 64 {
		t.Fatalf("sha = %q", p.SHA256)
	}
}

func TestCanonicalFormIsAFixedPoint(t *testing.T) {
	p, err := Parse(sample(t))
	if err != nil {
		t.Fatal(err)
	}
	q, err := Parse(p.Canonical)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p.Canonical, q.Canonical) || p.SHA256 != q.SHA256 {
		t.Fatal("Parse(Canonical) changed the bytes")
	}
}

// The dedupe guarantee: formatting and intent order do not change identity.
func TestHashIgnoresFormattingAndOrder(t *testing.T) {
	raw := sample(t)
	base, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	intents := generic["intents"].([]any)
	for i, j := 0, len(intents)-1; i < j; i, j = i+1, j-1 {
		intents[i], intents[j] = intents[j], intents[i]
	}
	generic["unknown_field"] = "ignored"
	reordered, _ := json.MarshalIndent(generic, "", "    ")

	other, err := Parse(reordered)
	if err != nil {
		t.Fatal(err)
	}
	if other.SHA256 != base.SHA256 {
		t.Fatal("reordered/reformatted dataset hashed differently")
	}
}

func TestHashChangesWithContent(t *testing.T) {
	raw := sample(t)
	base, _ := Parse(raw)
	changed := bytes.Replace(raw, []byte(`"400000000000000"`), []byte(`"400000000000001"`), 1)
	p, err := Parse(changed)
	if err != nil {
		t.Fatal(err)
	}
	if p.SHA256 == base.SHA256 {
		t.Fatal("different min_out produced the same hash")
	}
}

func TestParseRejectsInvalidDatasets(t *testing.T) {
	raw := sample(t)
	cases := map[string][]byte{
		"not json":       []byte("{"),
		"no intents":     []byte(`{"name":"x","intents":[]}`),
		"no name":        bytes.Replace(raw, []byte(`"name": "sample: 8 intents across three pairs"`), []byte(`"name": ""`), 1),
		"duplicate id":   bytes.Replace(raw, []byte(`"i-002"`), []byte(`"i-001"`), 1),
		"float amount":   bytes.Replace(raw, []byte(`"1000000000"`), []byte(`"1000000000.5"`), 1),
		"window flipped": bytes.Replace(raw, []byte(`"to": 1764000420`), []byte(`"to": 1`), 1),
	}
	for name, b := range cases {
		_, err := Parse(b)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: got %v, want ValidationError", name, err)
			continue
		}
		if strings.Contains(ve.Error(), os.TempDir()) {
			t.Errorf("%s: error leaks temp path: %v", name, ve)
		}
	}
}
