package sandbox

import (
	"context"
	"testing"
	"time"
)

func TestUserPoolAcquireTimesOutWhenExhausted(t *testing.T) {
	p := NewUserPool(61000, 1, 65534)
	uid, err := p.acquire(context.Background(), time.Second)
	if err != nil || uid != 61000 {
		t.Fatalf("uid=%d err=%v", uid, err)
	}
	if _, err := p.acquire(context.Background(), 20*time.Millisecond); err == nil || IsFailure(err) {
		t.Fatalf("exhausted pool: got %v, want a platform (retryable) error", err)
	}
}
