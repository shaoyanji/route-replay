// Package sourceref parses and validates where a strategy's code comes from.
//
// A source reference is the only thing about a strategy the worker trusts, so
// its grammar is strict and lives in one place that both the API (which
// validates on submit) and the worker (which acts on it) share. Three kinds
// exist:
//
//	builtin:<name>                           a reference strategy shipped with the harness
//	git+https://host/path@<40-hex sha>[#dir]  a package in a git repository, pinned to a commit
//	upload:sha256:<hex>                      a single Go file stored content-addressed
//
// Git refs must name a full commit, never a branch or tag: a branch moves, and
// a score that cannot be reproduced from its source_ref is not worth storing.
package sourceref

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/shaoyanji/route-replay/internal/strategies"
)

// Kind is the type of source.
type Kind string

// Source kinds.
const (
	Builtin Kind = "builtin"
	Git     Kind = "git"
	Upload  Kind = "upload"
)

// MaxUploadBytes is the largest single Go file accepted.
const MaxUploadBytes = 256 << 10

// Ref is a parsed source reference.
type Ref struct {
	Kind Kind
	// Name is the builtin strategy name (Builtin).
	Name string
	// Repo, Commit and Dir locate a package in git (Git).
	Repo   string
	Commit string
	Dir    string
	// SHA256 is the hash of an uploaded file (Upload).
	SHA256 string
}

var (
	commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	shaRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ErrInvalid is wrapped by every parse and validation error.
var ErrInvalid = errors.New("invalid source")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// String renders the canonical form stored in strategies.source_ref.
func (r Ref) String() string {
	switch r.Kind {
	case Builtin:
		return "builtin:" + r.Name
	case Git:
		s := "git+" + r.Repo + "@" + r.Commit
		if r.Dir != "" {
			s += "#" + r.Dir
		}
		return s
	case Upload:
		return "upload:sha256:" + r.SHA256
	}
	return ""
}

// Parse parses a canonical source reference string.
func Parse(s string) (Ref, error) {
	switch {
	case strings.HasPrefix(s, "builtin:"):
		return NewBuiltin(strings.TrimPrefix(s, "builtin:"))
	case strings.HasPrefix(s, "upload:sha256:"):
		h := strings.TrimPrefix(s, "upload:sha256:")
		if !shaRe.MatchString(h) {
			return Ref{}, invalid("upload hash must be 64 lowercase hex characters")
		}
		return Ref{Kind: Upload, SHA256: h}, nil
	case strings.HasPrefix(s, "git+"):
		rest := strings.TrimPrefix(s, "git+")
		rest, dir, _ := strings.Cut(rest, "#")
		at := strings.LastIndex(rest, "@")
		if at < 0 {
			return Ref{}, invalid("git source must be git+<https url>@<commit>")
		}
		return NewGit(rest[:at], rest[at+1:], dir)
	}
	return Ref{}, invalid("unknown source kind")
}

// BuiltinNames lists the reference strategies a builtin ref may name, in the
// harness's stable order.
func BuiltinNames() []string {
	all := strategies.All()
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = s.Name()
	}
	return out
}

// NewBuiltin validates a builtin strategy name.
func NewBuiltin(name string) (Ref, error) {
	for _, n := range BuiltinNames() {
		if n == name {
			return Ref{Kind: Builtin, Name: name}, nil
		}
	}
	return Ref{}, invalid("unknown builtin strategy %q (have %s)", name, strings.Join(BuiltinNames(), ", "))
}

// NewGit validates a git repository URL, commit and optional subdirectory.
func NewGit(repo, commit, dir string) (Ref, error) {
	u, err := url.Parse(repo)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(repo, " \t\n") {
		return Ref{}, invalid("git repo must be a plain https URL without credentials")
	}
	if !commitRe.MatchString(commit) {
		return Ref{}, invalid("git commit must be a full 40-character lowercase sha, not a branch or tag")
	}
	if dir != "" {
		clean := path.Clean(dir)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsAny(dir, "\\ \t\n") {
			return Ref{}, invalid("git dir must be a relative path inside the repository")
		}
		if clean == "." {
			clean = ""
		}
		dir = clean
	}
	return Ref{Kind: Git, Repo: repo, Commit: commit, Dir: dir}, nil
}

// HashUpload returns the content hash used for an uploaded file.
func HashUpload(src []byte) string {
	sum := sha256.Sum256(src)
	return hex.EncodeToString(sum[:])
}

// ValidateGoSource checks that an uploaded file satisfies the submission
// contract: a single non-main Go package declaring
//
//	func New() routereplay.Strategy
//
// It only parses; it does not type-check or compile, so it is cheap enough to
// run in the request path and safe to run on untrusted input.
func ValidateGoSource(src []byte) error {
	if len(src) == 0 {
		return invalid("uploaded file is empty")
	}
	if len(src) > MaxUploadBytes {
		return invalid("uploaded file exceeds %d bytes", MaxUploadBytes)
	}
	f, err := parser.ParseFile(token.NewFileSet(), "strategy.go", src, parser.SkipObjectResolution)
	if err != nil {
		return invalid("uploaded file does not parse as Go: %v", err)
	}
	if f.Name.Name == "main" {
		return invalid("uploaded file must not be package main; declare a library package with func New()")
	}
	for _, imp := range f.Imports {
		if imp.Name != nil && imp.Name.Name == "C" || imp.Path.Value == `"C"` {
			return invalid("cgo is not allowed")
		}
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "New" {
			continue
		}
		if fn.Type.TypeParams != nil || fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 1 {
			return invalid("New must take no arguments and return exactly one routereplay.Strategy")
		}
		return nil
	}
	return invalid("uploaded file must declare func New() routereplay.Strategy")
}
