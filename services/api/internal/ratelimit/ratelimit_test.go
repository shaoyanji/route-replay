package ratelimit

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestBurstThenRefill(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := New(c.now)
	for i := 0; i < 3; i++ {
		if d := l.Allow("k", 1, 3); !d.Allowed {
			t.Fatalf("request %d denied within burst", i)
		}
	}
	d := l.Allow("k", 1, 3)
	if d.Allowed || d.RetryAfter <= 0 || d.RetryAfter > time.Second {
		t.Fatalf("over burst: %+v", d)
	}
	c.t = c.t.Add(time.Second)
	if d := l.Allow("k", 1, 3); !d.Allowed {
		t.Fatal("not refilled after 1s")
	}
}

func TestKeysAreIndependent(t *testing.T) {
	l := New((&clock{t: time.Unix(0, 0)}).now)
	l.Allow("a", 1, 1)
	if d := l.Allow("a", 1, 1); d.Allowed {
		t.Fatal("a should be limited")
	}
	if d := l.Allow("b", 1, 1); !d.Allowed {
		t.Fatal("b limited by a's traffic")
	}
}

func TestRefillCapsAtBurst(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := New(c.now)
	l.Allow("k", 10, 2)
	c.t = c.t.Add(time.Hour)
	if d := l.Allow("k", 10, 2); d.Remaining != 1 {
		t.Fatalf("remaining = %d, want 1 (burst 2 minus this request)", d.Remaining)
	}
}

func TestIdleBucketsAreSwept(t *testing.T) {
	c := &clock{t: time.Unix(0, 0)}
	l := New(c.now)
	l.Allow("old", 1, 1)
	c.t = c.t.Add(time.Hour)
	for i := 0; i < 1024; i++ {
		l.Allow("new", 1000, 1000)
	}
	if l.Len() != 1 {
		t.Fatalf("len = %d, want 1", l.Len())
	}
}
