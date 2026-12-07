package gitegress

import (
	"net/http"
	"net/url"
	"testing"
)

func TestClientWithProxy(t *testing.T) {
	client := ClientWithProxy(nil, "http://user:secret@proxy.example.com:8080", "internal.example.com, 10.0.0.0/8")
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("transport is not *http.Transport")
	}
	if transport.Proxy == nil {
		t.Fatal("proxy func is nil")
	}
	proxyFor := func(raw string) *url.URL {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		u, err := transport.Proxy(req)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	if got := proxyFor("https://github.com/user"); got == nil || got.Host != "proxy.example.com:8080" {
		t.Fatalf("github.com should use the proxy, got %v", got)
	}
	if got := proxyFor("https://internal.example.com/api"); got != nil {
		t.Fatalf("internal.example.com should bypass the proxy, got %v", got)
	}
	if got := proxyFor("https://10.1.2.3/api"); got != nil {
		t.Fatalf("10.1.2.3 should bypass the proxy, got %v", got)
	}
	if got := proxyFor("https://other.example.com/api"); got == nil {
		t.Fatal("other.example.com should use the proxy")
	}
	// Invalid proxy URL falls back to the plain client.
	plain := ClientWithProxy(nil, "://bad", "")
	if plain.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("invalid proxy URL should fall back to no proxy")
	}
}

func TestMatchNoProxy(t *testing.T) {
	cases := []struct {
		host, list string
		want       bool
	}{
		{"internal.example.com", "internal.example.com", true},
		{"other.example.com", "internal.example.com", false},
		{"a.example.com", ".example.com", true},
		{"example.com", ".example.com", true},
		{"example.com.evil.com", ".example.com", false},
		{"10.1.2.3", "10.0.0.0/8", true},
		{"192.168.1.1", "10.0.0.0/8", false},
		{"192.168.1.1", "192.168.1.1", true},
		{"anything.example.com", "*", true},
		{"example.com", "", false},
		{"EXAMPLE.COM", "example.com", true},
	}
	for _, c := range cases {
		if got := matchNoProxy(c.host, c.list); got != c.want {
			t.Errorf("matchNoProxy(%q, %q) = %v, want %v", c.host, c.list, got, c.want)
		}
	}
}
