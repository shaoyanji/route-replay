// Package apikey generates, parses and hashes the bearer tokens the API
// accepts.
//
// It is deliberately separate from the HTTP layer and from storage: the format
// of a key and the rule "only the hash is ever stored" are security decisions
// that should be reviewable in one small file, and testable without a server
// or a database.
//
// A key looks like
//
//	rr_<prefix>_<secret>
//
// where prefix is 8 lowercase alphanumerics used as a public lookup handle and
// secret is 32 base62 characters (about 190 bits). The database stores the
// prefix, the last four characters of the secret, and the SHA-256 of the whole
// key. Because the secret is high-entropy random data rather than a password,
// a single fast hash is sufficient: there is nothing to brute-force.
package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const (
	// Scheme is the fixed leading component of every key.
	Scheme = "rr"
	// PrefixLen is the length of the public lookup prefix.
	PrefixLen = 8
	// SecretLen is the length of the random secret.
	SecretLen = 32

	prefixAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	secretAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

// ErrMalformed is returned by Parse for anything that is not a well-formed key.
// It intentionally carries no detail about which part was wrong.
var ErrMalformed = errors.New("apikey: malformed key")

// Key is a parsed API key. The zero value is not a valid key.
type Key struct {
	// Prefix is the public lookup handle.
	Prefix string
	secret string
}

// String returns the full plaintext key. Only call this to show a freshly
// generated key to its owner; never log it.
func (k Key) String() string { return Scheme + "_" + k.Prefix + "_" + k.secret }

// Hash returns the SHA-256 of the full key, which is what storage keeps.
func (k Key) Hash() []byte {
	sum := sha256.Sum256([]byte(k.String()))
	return sum[:]
}

// Last4 returns the last four characters of the secret, safe to display.
func (k Key) Last4() string { return k.secret[len(k.secret)-4:] }

// Redacted renders the key with the secret masked, for logs and UIs.
func (k Key) Redacted() string { return Scheme + "_" + k.Prefix + "_…" + k.Last4() }

// Matches reports, in constant time, whether this key hashes to stored.
func (k Key) Matches(stored []byte) bool {
	return subtle.ConstantTimeCompare(k.Hash(), stored) == 1
}

// Generate returns a new random key.
func Generate() (Key, error) {
	p, err := randomString(prefixAlphabet, PrefixLen)
	if err != nil {
		return Key{}, err
	}
	s, err := randomString(secretAlphabet, SecretLen)
	if err != nil {
		return Key{}, err
	}
	return Key{Prefix: p, secret: s}, nil
}

// Parse validates the shape of a plaintext key. It does not check the key
// exists; that is the store's job.
func Parse(raw string) (Key, error) {
	parts := strings.Split(raw, "_")
	if len(parts) != 3 || parts[0] != Scheme {
		return Key{}, ErrMalformed
	}
	if !onlyFrom(parts[1], prefixAlphabet, PrefixLen) || !onlyFrom(parts[2], secretAlphabet, SecretLen) {
		return Key{}, ErrMalformed
	}
	return Key{Prefix: parts[1], secret: parts[2]}, nil
}

// FromBearer extracts and parses a key from an Authorization header value of
// the form "Bearer <key>".
func FromBearer(header string) (Key, error) {
	const scheme = "bearer "
	if len(header) <= len(scheme) || !strings.EqualFold(header[:len(scheme)], scheme) {
		return Key{}, ErrMalformed
	}
	return Parse(strings.TrimSpace(header[len(scheme):]))
}

func onlyFrom(s, alphabet string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(alphabet, s[i]) < 0 {
			return false
		}
	}
	return true
}

func randomString(alphabet string, n int) (string, error) {
	max := big.NewInt(int64(len(alphabet)))
	b := make([]byte, n)
	for i := range b {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("apikey: read random: %w", err)
		}
		b[i] = alphabet[idx.Int64()]
	}
	return string(b), nil
}
