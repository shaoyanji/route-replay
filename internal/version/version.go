// Package version carries build metadata stamped in at release time.
//
// The defaults are what you get from a plain `go build`. Releases override them
// with -ldflags so a published binary can name the exact commit it came from:
//
//	go build -ldflags "\
//	  -X github.com/shaoyanji/route-replay/internal/version.Version=v0.1.0 \
//	  -X github.com/shaoyanji/route-replay/internal/version.Commit=$(git rev-parse --short HEAD) \
//	  -X github.com/shaoyanji/route-replay/internal/version.Date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
//	  ./cmd/routereplay
package version

import "runtime"

// Build metadata. Overridden with -ldflags at release time.
var (
	// Version is the semantic version of this build.
	Version = "v0.0.1"
	// Commit is the short git SHA this binary was built from.
	Commit = "none"
	// Date is the UTC build timestamp in RFC 3339.
	Date = "unknown"
)

// String renders the full build stamp, e.g.
// "v0.1.0 (a1b2c3d, go1.23.4)".
func String() string {
	return Version + " (" + Commit + ", " + runtime.Version() + ")"
}

// Detail renders the stamp with the build date, for `routereplay version`.
func Detail() string {
	return "routereplay " + Version + "\ncommit:  " + Commit + "\nbuilt:   " + Date + "\ngo:      " + runtime.Version()
}
