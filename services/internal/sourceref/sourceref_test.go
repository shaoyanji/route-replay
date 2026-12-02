package sourceref

import (
	"errors"
	"strings"
	"testing"
)

const commit = "0123456789abcdef0123456789abcdef01234567"

func TestParseRoundTrips(t *testing.T) {
	for _, s := range []string{
		"builtin:split",
		"git+https://github.com/acme/router@" + commit,
		"git+https://github.com/acme/router@" + commit + "#cmd/strategy",
		"upload:sha256:" + strings.Repeat("ab", 32),
	} {
		r, err := Parse(s)
		if err != nil {
			t.Errorf("Parse(%q) = %v", s, err)
			continue
		}
		if r.String() != s {
			t.Errorf("Parse(%q).String() = %q", s, r.String())
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{
		"",
		"builtin:nope",
		"git+http://github.com/acme/router@" + commit,
		"git+https://user:pw@github.com/acme/router@" + commit,
		"git+https://github.com/acme/router@main",
		"git+https://github.com/acme/router@" + strings.ToUpper(commit),
		"git+https://github.com/acme/router@" + commit + "#../etc",
		"git+https://github.com/acme/router@" + commit + "#/abs",
		"upload:sha256:xyz",
		"file:///etc/passwd",
	} {
		if _, err := Parse(s); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %v, want ErrInvalid", s, err)
		}
	}
}

func TestBuiltinNamesMatchReferenceStrategies(t *testing.T) {
	got := strings.Join(BuiltinNames(), ",")
	if got != "naive,greedy,split,flaky,slippage" {
		t.Fatalf("BuiltinNames() = %s", got)
	}
}

func TestValidateGoSource(t *testing.T) {
	good := `package mine
import "github.com/shaoyanji/route-replay/pkg/routereplay"
func New() routereplay.Strategy { return nil }`
	if err := ValidateGoSource([]byte(good)); err != nil {
		t.Fatalf("good source rejected: %v", err)
	}
	bad := map[string]string{
		"empty":     "",
		"syntax":    "package x\nfunc (",
		"main":      "package main\nfunc New() int { return 0 }",
		"no New":    "package x\nfunc Make() int { return 0 }",
		"New args":  "package x\nfunc New(n int) int { return n }",
		"New multi": "package x\nfunc New() (int, error) { return 0, nil }",
		"method":    "package x\ntype T struct{}\nfunc (T) New() int { return 0 }",
		"cgo":       "package x\nimport \"C\"\nfunc New() int { return 0 }",
		"too big":   "package x\n//" + strings.Repeat("a", MaxUploadBytes),
	}
	for name, src := range bad {
		if err := ValidateGoSource([]byte(src)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}
