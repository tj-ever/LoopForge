package gitwork

import (
	"context"
	"strings"
	"testing"
)

func TestWithProxyRoundTrip(t *testing.T) {
	ctx := WithProxy(context.Background(), "http://user:secret@proxy.example.com:8080", "internal.example.com")
	url, noProxy, ok := ProxyFrom(ctx)
	if !ok || url != "http://user:secret@proxy.example.com:8080" || noProxy != "internal.example.com" {
		t.Fatalf("ProxyFrom = %q, %q, %v", url, noProxy, ok)
	}
	if _, _, ok := ProxyFrom(context.Background()); ok {
		t.Fatal("empty ctx should have no proxy")
	}
	if _, _, ok := ProxyFrom(WithProxy(context.Background(), "  ", "")); ok {
		t.Fatal("empty proxy URL should not attach a proxy")
	}
}

func TestProxyEnvVarsHTTP(t *testing.T) {
	vars := ProxyEnvVars("http://proxy.example.com:8080", "internal.example.com")
	if vars["HTTP_PROXY"] != "http://proxy.example.com:8080" || vars["HTTPS_PROXY"] != "http://proxy.example.com:8080" {
		t.Fatalf("HTTP proxy vars = %v", vars)
	}
	if vars["http_proxy"] != "http://proxy.example.com:8080" || vars["https_proxy"] != "http://proxy.example.com:8080" {
		t.Fatalf("lowercase proxy vars = %v", vars)
	}
	if _, ok := vars["ALL_PROXY"]; ok {
		t.Fatalf("HTTP proxy must not set ALL_PROXY: %v", vars)
	}
	if vars["NO_PROXY"] != "internal.example.com,localhost,127.0.0.1" {
		t.Fatalf("NO_PROXY = %q", vars["NO_PROXY"])
	}
}

func TestProxyEnvVarsSOCKS(t *testing.T) {
	vars := ProxyEnvVars("socks5h://10.0.0.5:1080", "")
	if vars["ALL_PROXY"] != "socks5h://10.0.0.5:1080" || vars["all_proxy"] != "socks5h://10.0.0.5:1080" {
		t.Fatalf("SOCKS proxy vars = %v", vars)
	}
	if vars["HTTP_PROXY"] != "socks5h://10.0.0.5:1080" || vars["HTTPS_PROXY"] != "socks5h://10.0.0.5:1080" {
		t.Fatalf("SOCKS proxy must also set HTTP(S)_PROXY: %v", vars)
	}
	if vars["NO_PROXY"] != "localhost,127.0.0.1" {
		t.Fatalf("NO_PROXY = %q", vars["NO_PROXY"])
	}
}

func TestProxyEnvVarsInvalid(t *testing.T) {
	if vars := ProxyEnvVars("", ""); vars != nil {
		t.Fatalf("empty proxy URL should yield no vars: %v", vars)
	}
	if vars := ProxyEnvVars("ftp://proxy.example.com:21", ""); vars != nil {
		t.Fatalf("unsupported scheme should yield no vars: %v", vars)
	}
}

func TestMergeNoProxyDedup(t *testing.T) {
	got := mergeNoProxy("localhost, internal.example.com, 127.0.0.1")
	if got != "localhost,internal.example.com,127.0.0.1" {
		t.Fatalf("mergeNoProxy = %q", got)
	}
}

func TestWithProxyEnvOverridesContainerVars(t *testing.T) {
	ctx := WithProxy(context.Background(), "http://proxy.example.com:8080", "")
	env := []string{"HTTP_PROXY=http://container:3128", "FOO=bar", "NO_PROXY=old.example.com"}
	env = withProxyEnv(env, ctx)
	got := map[string]string{}
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		got[key] = value
	}
	if got["HTTP_PROXY"] != "http://proxy.example.com:8080" {
		t.Fatalf("HTTP_PROXY = %q", got["HTTP_PROXY"])
	}
	if got["NO_PROXY"] != "localhost,127.0.0.1" {
		t.Fatalf("NO_PROXY = %q", got["NO_PROXY"])
	}
	if got["FOO"] != "bar" {
		t.Fatalf("unrelated vars must be kept: %v", got)
	}
	// Without a proxy in ctx the environment is untouched.
	env2 := withProxyEnv([]string{"HTTP_PROXY=http://container:3128"}, context.Background())
	if env2[0] != "HTTP_PROXY=http://container:3128" {
		t.Fatalf("no-proxy ctx must not touch env: %v", env2)
	}
}

func TestWithProxyRegistersPasswordForRedaction(t *testing.T) {
	ctx := WithProxy(context.Background(), "http://user:s3cr3t@proxy.example.com:8080", "")
	secrets := proxySecretsFrom(ctx)
	if len(secrets) != 1 || secrets[0] != "s3cr3t" {
		t.Fatalf("proxySecretsFrom = %v", secrets)
	}
	if text := redactContextGitSecrets(ctx, "connecting with s3cr3t failed"); !strings.Contains(text, "***") || strings.Contains(text, "s3cr3t") {
		t.Fatalf("proxy password must be redacted: %q", text)
	}
}
