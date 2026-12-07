package gitwork

import (
	"context"
	"net/url"
	"strings"
)

// Project proxy settings travel in the context, like the HTTP remote and SSH
// keys: the daemon cannot read the database, so the engine freezes the
// project's proxy into the invocation and the runner attaches it here.

type proxyCtxKey struct{}
type proxySecretsKey struct{}

type proxySettings struct {
	url     string
	noProxy string
}

// WithProxy attaches a project proxy to ctx. An empty proxy URL leaves ctx
// unchanged. The proxy password, when present, is registered for output
// redaction so it can never leak through git output.
func WithProxy(ctx context.Context, proxyURL, noProxy string) context.Context {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return ctx
	}
	ctx = context.WithValue(ctx, proxyCtxKey{}, proxySettings{url: proxyURL, noProxy: strings.TrimSpace(noProxy)})
	if u, err := url.Parse(proxyURL); err == nil && u.User != nil {
		if password, hasPassword := u.User.Password(); hasPassword && password != "" {
			secrets, _ := ctx.Value(proxySecretsKey{}).([]string)
			ctx = context.WithValue(ctx, proxySecretsKey{}, append(append([]string(nil), secrets...), password))
		}
	}
	return ctx
}

// ProxyFrom returns the proxy settings WithProxy put in ctx.
func ProxyFrom(ctx context.Context) (proxyURL, noProxy string, ok bool) {
	if ctx == nil {
		return "", "", false
	}
	settings, ok := ctx.Value(proxyCtxKey{}).(proxySettings)
	if !ok || strings.TrimSpace(settings.url) == "" {
		return "", "", false
	}
	return settings.url, settings.noProxy, true
}

// proxySecretsFrom returns the proxy passwords registered for redaction.
func proxySecretsFrom(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	secrets, _ := ctx.Value(proxySecretsKey{}).([]string)
	return secrets
}

// ProxyEnvVars maps a proxy URL and no-proxy list to the environment
// variables git, curl and other HTTP clients read. The mapping is shared by
// host-side git commands and the sandbox default environment.
//
//   - http/https proxies set HTTP_PROXY and HTTPS_PROXY (and lowercase).
//   - socks5/socks5h proxies set ALL_PROXY (and lowercase) and also
//     HTTP_PROXY/HTTPS_PROXY to the same URL, for tools that only read those.
//   - NO_PROXY (and lowercase) always carries localhost and 127.0.0.1 so
//     loopback traffic never enters the proxy.
func ProxyEnvVars(proxyURL, noProxy string) map[string]string {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return nil
	}
	u, err := url.Parse(proxyURL)
	if err != nil {
		return nil
	}
	vars := map[string]string{}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		vars["HTTP_PROXY"] = proxyURL
		vars["HTTPS_PROXY"] = proxyURL
		vars["http_proxy"] = proxyURL
		vars["https_proxy"] = proxyURL
	case "socks5", "socks5h":
		vars["ALL_PROXY"] = proxyURL
		vars["all_proxy"] = proxyURL
		vars["HTTP_PROXY"] = proxyURL
		vars["HTTPS_PROXY"] = proxyURL
		vars["http_proxy"] = proxyURL
		vars["https_proxy"] = proxyURL
	default:
		return nil
	}
	merged := mergeNoProxy(noProxy)
	vars["NO_PROXY"] = merged
	vars["no_proxy"] = merged
	return vars
}

// mergeNoProxy appends the loopback entries to a project no-proxy list,
// deduplicated, preserving the project's order.
func mergeNoProxy(noProxy string) string {
	seen := map[string]bool{}
	var out []string
	for _, item := range strings.Split(noProxy, ",") {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	for _, item := range []string{"localhost", "127.0.0.1"} {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return strings.Join(out, ",")
}

// withProxyEnv merges the context's proxy into env, overriding any
// container-level proxy variables so the project proxy always wins.
func withProxyEnv(env []string, ctx context.Context) []string {
	proxyURL, noProxy, ok := ProxyFrom(ctx)
	if !ok {
		return env
	}
	for key, value := range ProxyEnvVars(proxyURL, noProxy) {
		env = WithEnvValue(env, key, value)
	}
	return env
}
