package refresher

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ErrBlockedWebhookTarget reports that a webhook destination is private,
// loopback, or link-local. Subscription URLs come from API callers, so the
// server must not let them reach its own network or metadata services.
var ErrBlockedWebhookTarget = errors.New("refresher: webhook target is private, loopback, or link-local")

// extraBlockedPrefixes are non-public IPv4 ranges that the netip predicates
// do not already classify as private, loopback, link-local, or multicast.
var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

// ValidateWebhookURL checks that rawURL is an absolute HTTP or HTTPS URL whose
// host is not obviously private, loopback, or link-local. Hostnames are not
// resolved here: delivery resolves them again and checks every address, which
// also covers DNS that changes between validation and delivery.
func ValidateWebhookURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("url must be an absolute http or https URL")
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return errors.New("url must be an absolute http or https URL")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("%w: %s", ErrBlockedWebhookTarget, host)
	}
	if addr, err := netip.ParseAddr(host); err == nil && isBlockedIP(addr) {
		return fmt.Errorf("%w: %s", ErrBlockedWebhookTarget, host)
	}
	return nil
}

// isBlockedIP reports whether addr is not a public destination a webhook may
// reach.
func isBlockedIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.Zone() != "" {
		return true
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsUnspecified() || addr.IsMulticast() ||
		addr.IsInterfaceLocalMulticast() || !addr.IsGlobalUnicast() {
		return true
	}
	for _, prefix := range extraBlockedPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// newGuardedWebhookClient builds the HTTP client used for subscription
// deliveries. It rejects private destinations at connection time and on every
// redirect, and ignores proxy environment variables because a proxy would
// hide the real destination from the address check.
func newGuardedWebhookClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = guardedDialContext(&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	})
	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: guardedCheckRedirect,
	}
}

func guardedCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("refresher: stopped after 10 redirects")
	}
	return ValidateWebhookURL(req.URL.String())
}

func guardedDialContext(dialer *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("refresher: invalid webhook address %q: %w", addr, err)
		}

		lookupHost := strings.TrimSuffix(strings.ToLower(host), ".")
		if lookupHost == "localhost" || strings.HasSuffix(lookupHost, ".localhost") {
			return nil, fmt.Errorf("%w: %s", ErrBlockedWebhookTarget, host)
		}

		var ips []netip.Addr
		if ip, err := netip.ParseAddr(host); err == nil {
			ips = []netip.Addr{ip}
		} else {
			ips, err = net.DefaultResolver.LookupNetIP(ctx, "ip", lookupHost)
			if err != nil {
				return nil, fmt.Errorf("refresher: resolving webhook host %q: %w", host, err)
			}
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("refresher: webhook host %q resolved to no addresses", host)
		}

		// Reject the whole host when any answer is private: a mixed answer
		// must not let a rebinding name slip through on a later attempt.
		for _, ip := range ips {
			if isBlockedIP(ip) {
				return nil, fmt.Errorf("%w: %s resolves to %s", ErrBlockedWebhookTarget, host, ip)
			}
		}

		// Dial the checked address directly so a second DNS lookup cannot
		// swap a public answer for a private one.
		var lastErr error
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
}
