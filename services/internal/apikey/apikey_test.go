package apikey

import (
	"strings"
	"testing"
)

func TestGenerateRoundTripsThroughParse(t *testing.T) {
	k, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(k.String())
	if err != nil {
		t.Fatalf("Parse(generated) = %v", err)
	}
	if p.String() != k.String() || !p.Matches(k.Hash()) {
		t.Fatal("parsed key does not match generated key")
	}
}

func TestGeneratedKeysAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		k, err := Generate()
		if err != nil {
			t.Fatal(err)
		}
		if seen[k.String()] {
			t.Fatal("duplicate key generated")
		}
		seen[k.String()] = true
	}
}

func TestParseRejectsMalformedKeys(t *testing.T) {
	good := "rr_abcd1234_" + strings.Repeat("A", SecretLen)
	if _, err := Parse(good); err != nil {
		t.Fatalf("Parse(%q) = %v", good, err)
	}
	cases := map[string]string{
		"empty":          "",
		"wrong scheme":   "sk_abcd1234_" + strings.Repeat("A", SecretLen),
		"short prefix":   "rr_abc_" + strings.Repeat("A", SecretLen),
		"upper prefix":   "rr_ABCD1234_" + strings.Repeat("A", SecretLen),
		"short secret":   "rr_abcd1234_" + strings.Repeat("A", SecretLen-1),
		"bad secret":     "rr_abcd1234_" + strings.Repeat("-", SecretLen),
		"extra part":     good + "_x",
		"trailing space": good + " ",
	}
	for name, raw := range cases {
		if _, err := Parse(raw); err != ErrMalformed {
			t.Errorf("%s: Parse(%q) = %v, want ErrMalformed", name, raw, err)
		}
	}
}

func TestMatchesRejectsOtherHashes(t *testing.T) {
	a, _ := Generate()
	b, _ := Generate()
	if a.Matches(b.Hash()) {
		t.Fatal("key matched another key's hash")
	}
	if a.Matches(nil) {
		t.Fatal("key matched an empty hash")
	}
}

func TestFromBearer(t *testing.T) {
	k, _ := Generate()
	for _, h := range []string{"Bearer " + k.String(), "bearer " + k.String(), "BEARER  " + k.String()} {
		got, err := FromBearer(h)
		if err != nil || got.String() != k.String() {
			t.Errorf("FromBearer(%q) = %v, %v", h, got.Redacted(), err)
		}
	}
	for _, h := range []string{"", "Bearer", "Basic " + k.String(), k.String()} {
		if _, err := FromBearer(h); err == nil {
			t.Errorf("FromBearer(%q) accepted", h)
		}
	}
}

func TestRedactedHidesSecret(t *testing.T) {
	k, _ := Generate()
	r := k.Redacted()
	if strings.Contains(r, k.secret) || !strings.HasSuffix(r, k.Last4()) || !strings.Contains(r, k.Prefix) {
		t.Fatalf("Redacted() = %q", r)
	}
}
