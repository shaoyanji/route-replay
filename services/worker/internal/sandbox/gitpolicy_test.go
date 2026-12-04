package sandbox

import (
	"context"
	"net/netip"
	"testing"
)

func resolver(addrs ...string) func(context.Context, string) ([]netip.Addr, error) {
	return func(context.Context, string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range addrs {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
}

func TestGitPolicyRejectsInternalTargets(t *testing.T) {
	cases := map[string]struct {
		policy GitPolicy
		repo   string
	}{
		"host not allowed":  {GitPolicy{LookupIP: resolver("140.82.112.3")}, "https://internal.corp/x/y"},
		"ip literal":        {GitPolicy{LookupIP: resolver("10.0.0.5")}, "https://10.0.0.5/x"},
		"loopback":          {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("127.0.0.1")}, "https://evil.example/x"},
		"metadata":          {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("169.254.169.254")}, "https://evil.example/x"},
		"private v6":        {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("fd00::1")}, "https://evil.example/x"},
		"mapped private v4": {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("::ffff:192.168.1.1")}, "https://evil.example/x"},
		"cgnat":             {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("100.64.1.1")}, "https://evil.example/x"},
		"one bad address":   {GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("140.82.112.3", "10.1.1.1")}, "https://evil.example/x"},
		"other port":        {GitPolicy{LookupIP: resolver("140.82.112.3")}, "https://github.com:8443/x/y"},
		"not https":         {GitPolicy{LookupIP: resolver("140.82.112.3")}, "http://github.com/x/y"},
	}
	for name, c := range cases {
		if _, err := c.policy.check(context.Background(), c.repo); err == nil || !IsFailure(err) {
			t.Errorf("%s: got %v, want a submission failure", name, err)
		}
	}
}

func TestGitPolicyPinsCheckedAddress(t *testing.T) {
	pin, err := GitPolicy{LookupIP: resolver("140.82.112.3")}.check(context.Background(), "https://GitHub.com/acme/router")
	if err != nil || pin != "github.com:443:140.82.112.3" {
		t.Fatalf("pin=%q err=%v", pin, err)
	}
	pin, err = GitPolicy{AllowedHosts: []string{"*"}, LookupIP: resolver("2606:4700::1")}.check(context.Background(), "https://git.example/x")
	if err != nil || pin != "git.example:443:[2606:4700::1]" {
		t.Fatalf("v6 pin=%q err=%v", pin, err)
	}
}
