package version

import (
	"runtime"
	"strings"
	"testing"
)

func TestStringIncludesVersionAndGo(t *testing.T) {
	s := String()
	if !strings.Contains(s, Version) {
		t.Errorf("String() = %q, want it to contain %q", s, Version)
	}
	if !strings.Contains(s, runtime.Version()) {
		t.Errorf("String() = %q, want it to contain %q", s, runtime.Version())
	}
}

func TestDetailListsBuildFields(t *testing.T) {
	d := Detail()
	for _, want := range []string{"routereplay", "commit:", "built:", "go:"} {
		if !strings.Contains(d, want) {
			t.Errorf("Detail() missing %q:\n%s", want, d)
		}
	}
}

func TestDefaultsAreSet(t *testing.T) {
	if Version == "" || Commit == "" || Date == "" {
		t.Fatalf("build metadata has an empty field: %q %q %q", Version, Commit, Date)
	}
}
