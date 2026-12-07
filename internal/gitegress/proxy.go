package gitegress

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// ClientWithProxy is Client with one project's proxy applied. The plain
// Client explicitly sets Proxy: nil and never reads HTTP_PROXY, so a project
// proxy would otherwise be ignored by token verification against an internal
// Git host.
//
// The proxy itself is a trusted, project-configured endpoint: dialing it
// bypasses the public-address egress check (internal proxies are private by
// definition). Direct (no-proxy) connections keep the checked dialer, and
// proxied requests never dial the Git host directly, so its address is never
// subject to the check either.
func ClientWithProxy(lookup HTTPSHostLookup, proxyURL, noProxy string) *http.Client {
	parsed, err := url.Parse(strings.TrimSpace(proxyURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return Client(lookup)
	}
	client := Client(lookup)
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		return client
	}
	proxyHost, proxyPort := parsed.Hostname(), parsed.Port()
	baseDial := transport.DialContext
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if matchNoProxy(req.URL.Hostname(), noProxy) {
			return nil, nil
		}
		return parsed, nil
	}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if host, port, err := net.SplitHostPort(address); err == nil &&
			strings.EqualFold(host, proxyHost) && port == proxyPort {
			ctx, cancel := context.WithTimeout(ctx, connectTimeout)
			defer cancel()
			return (&net.Dialer{Timeout: connectTimeout}).DialContext(ctx, network, address)
		}
		return baseDial(ctx, network, address)
	}
	return client
}

// matchNoProxy reports whether host bypasses the proxy. Entries are host
// names (exact), dot-prefixed domain suffixes, IPs or CIDRs.
func matchNoProxy(host, list string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	for _, entry := range strings.Split(list, ",") {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if strings.HasPrefix(entry, ".") {
			if host == entry[1:] || strings.HasSuffix(host, entry) {
				return true
			}
			continue
		}
		if strings.Contains(entry, "/") {
			if _, prefix, err := net.ParseCIDR(entry); err == nil {
				if ip := net.ParseIP(host); ip != nil && prefix.Contains(ip) {
					return true
				}
			}
			continue
		}
		if entry == host {
			return true
		}
	}
	return false
}
