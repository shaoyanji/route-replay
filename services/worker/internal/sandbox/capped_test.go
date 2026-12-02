package sandbox

import (
	"bytes"
	"io"
	"testing"
)

// onlyReader hides any WriteTo, like the *os.File pipe os/exec drains, so
// io.Copy takes the destination's ReadFrom path if it has one.
type onlyReader struct{ io.Reader }

func TestCappedEnforcesLimitThroughIOCopy(t *testing.T) {
	c := &capped{max: 1 << 10}
	if _, ok := any(c).(io.ReaderFrom); ok {
		t.Fatal("capped implements io.ReaderFrom, which would bypass the size check")
	}
	_, err := io.Copy(c, onlyReader{bytes.NewReader(make([]byte, 1<<20))})
	if err == nil || !c.overflow {
		t.Fatalf("copy of 1 MiB into a 1 KiB cap: err=%v overflow=%v", err, c.overflow)
	}
	if len(c.Bytes()) > 1<<10 {
		t.Fatalf("buffered %d bytes past the cap", len(c.Bytes()))
	}
}

func TestCappedAcceptsUpToLimit(t *testing.T) {
	c := &capped{max: 8}
	if _, err := io.Copy(c, onlyReader{bytes.NewReader([]byte("12345678"))}); err != nil || c.String() != "12345678" {
		t.Fatalf("err=%v got %q", err, c.String())
	}
}
