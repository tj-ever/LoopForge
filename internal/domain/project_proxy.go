package domain

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// ProxyURLSchemes are the URL schemes a project proxy may use. socks5h keeps
// DNS resolution on the proxy side, which internal host names require.
var proxyURLSchemes = map[string]bool{
	"http":    true,
	"https":   true,
	"socks5":  true,
	"socks5h": true,
}

const (
	// MaxProxyURLLength bounds a stored proxy URL.
	MaxProxyURLLength = 512
	// MaxProxyNoProxyLength bounds the stored no-proxy list.
	MaxProxyNoProxyLength = 1024
)

// ValidateProxyURL checks a project proxy address. An empty string is valid
// and means the project does not use a proxy.
func ValidateProxyURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if len(raw) > MaxProxyURLLength {
		return fmt.Errorf("代理地址不能超过 %d 个字符", MaxProxyURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("代理地址格式不正确：%v", err)
	}
	if !proxyURLSchemes[strings.ToLower(u.Scheme)] {
		return errors.New("代理地址格式不正确：协议只支持 http、https、socks5、socks5h")
	}
	if u.Hostname() == "" {
		return errors.New("代理地址格式不正确：缺少主机")
	}
	if u.Port() == "" {
		return errors.New("代理地址格式不正确：必须显式指定端口")
	}
	if u.Fragment != "" || u.RawQuery != "" || u.Path != "" {
		return errors.New("代理地址格式不正确：不能带路径、查询参数或片段")
	}
	return nil
}

var proxyHostnameLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// ValidateProxyNoProxy checks a comma-separated no-proxy list. An empty
// string is valid and means no extra no-proxy entries.
func ValidateProxyNoProxy(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if len(raw) > MaxProxyNoProxyLength {
		return fmt.Errorf("不走代理的地址列表不能超过 %d 个字符", MaxProxyNoProxyLength)
	}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if err := validateNoProxyEntry(item); err != nil {
			return fmt.Errorf("不走代理的地址 %q 格式不正确：%v", item, err)
		}
	}
	return nil
}

func validateNoProxyEntry(item string) error {
	if strings.HasPrefix(item, ".") {
		if !validProxyHostname(item[1:]) {
			return errors.New("域名后缀不正确")
		}
		return nil
	}
	if strings.Contains(item, "/") {
		if _, _, err := net.ParseCIDR(item); err != nil {
			return errors.New("CIDR 不正确")
		}
		return nil
	}
	if ip := net.ParseIP(item); ip != nil {
		return nil
	}
	if !validProxyHostname(item) {
		return errors.New("主机名不正确")
	}
	return nil
}

func validProxyHostname(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !proxyHostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// MaskProxyURL hides the password of a proxy URL, keeping the scheme, user
// name and host visible. A URL without userinfo is returned unchanged.
func MaskProxyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return maskProxyURLFallback(raw)
	}
	if _, hasPassword := u.User.Password(); !hasPassword {
		return raw
	}
	u.User = url.UserPassword(u.User.Username(), "***")
	// url.URL escapes "*" in userinfo as %2A; the mask must read "***".
	return strings.ReplaceAll(u.String(), "%2A", "*")
}

// maskProxyURLFallback masks the userinfo of a URL that net/url cannot parse,
// without ever returning the raw credential.
func maskProxyURLFallback(raw string) string {
	schemeEnd := strings.Index(raw, "://")
	if schemeEnd < 0 {
		return raw
	}
	rest := raw[schemeEnd+3:]
	at := strings.Index(rest, "@")
	if at < 0 {
		return raw
	}
	if slash := strings.Index(rest, "/"); slash >= 0 && slash < at {
		return raw
	}
	return raw[:schemeEnd+3] + "***@" + rest[at+1:]
}

// MergeProxyURL merges a submitted proxy URL over the stored one so a
// masked password round-trip (or a host-only edit) does not drop the saved
// credential. submitted == "" keeps the stored value.
func MergeProxyURL(stored, submitted string) string {
	stored = strings.TrimSpace(stored)
	submitted = strings.TrimSpace(submitted)
	if submitted == "" {
		return stored
	}
	submittedURL, err := url.Parse(submitted)
	if err != nil {
		return submitted
	}
	storedURL, err := url.Parse(stored)
	if err != nil || storedURL.User == nil {
		return submitted
	}
	if submittedURL.User == nil {
		submittedURL.User = storedURL.User
		return submittedURL.String()
	}
	if password, hasPassword := submittedURL.User.Password(); hasPassword && password == "***" {
		submittedURL.User = storedURL.User
		return submittedURL.String()
	}
	return submitted
}
