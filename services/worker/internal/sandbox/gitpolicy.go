package sandbox

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

// DefaultGitHosts are the public forges git sources may come from unless the
// operator configures otherwise.
var DefaultGitHosts = []string{"github.com", "gitlab.com", "codeberg.org", "bitbucket.org"}

// GitPolicy decides which git remotes the worker may fetch from. A tenant
// controls the repository URL, so without it the worker could be pointed at
// services only reachable from its own network.
type GitPolicy struct {
	// AllowedHosts are exact host names; "*" allows any host that resolves
	// to public addresses only. Empty means DefaultGitHosts.
	AllowedHosts []string
	// LookupIP resolves a host; nil uses the system resolver.
	LookupIP func(ctx context.Context, host string) ([]netip.Addr, error)
}

// check validates repo against the policy and returns a curl resolve pin
// ("host:443:addr") that makes git connect to the address that was checked.
func (p GitPolicy) check(ctx context.Context, repo string) (string, error) {
	u, err := url.Parse(repo)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", failf("git repo must be a plain https URL")
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && port != "443" {
		return "", failf("git repo must use the default https port")
	}
	if !p.allowed(host) {
		return "", failf("git host %q is not allowed", host)
	}
	lookup := p.LookupIP
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	addrs, err := lookup(ctx, host)
	if err != nil || len(addrs) == 0 {
		return "", failf("could not resolve git host %q", host)
	}
	for _, a := range addrs {
		if !publicAddr(a) {
			return "", failf("git host %q resolves to a non-public address", host)
		}
	}
	a := addrs[0].Unmap()
	addr := a.String()
	if a.Is6() {
		addr = "[" + addr + "]"
	}
	return host + ":443:" + addr, nil
}

func (p GitPolicy) allowed(host string) bool {
	hosts := p.AllowedHosts
	if len(hosts) == 0 {
		hosts = DefaultGitHosts
	}
	for _, h := range hosts {
		if h == "*" || strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can reach private v4
	netip.MustParsePrefix("2001:db8::/32"),
}

// publicAddr reports whether a is a globally routable unicast address.
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() || !a.IsGlobalUnicast() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
