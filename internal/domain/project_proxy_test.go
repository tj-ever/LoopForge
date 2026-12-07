package domain

import "testing"

func TestValidateProxyURL(t *testing.T) {
	valid := []string{
		"",
		"http://proxy.example.com:8080",
		"https://proxy.example.com:3128",
		"socks5://10.0.0.5:1080",
		"socks5h://10.0.0.5:1080",
		"http://user:secret@proxy.example.com:8080",
		"http://127.0.0.1:7890",
	}
	for _, raw := range valid {
		if err := ValidateProxyURL(raw); err != nil {
			t.Errorf("ValidateProxyURL(%q) = %v, want nil", raw, err)
		}
	}
	invalid := []string{
		"proxy.example.com:8080",
		"ftp://proxy.example.com:21",
		"http://proxy.example.com",
		"http://proxy.example.com:8080/path",
		"http://proxy.example.com:8080?x=1",
		"http://proxy.example.com:8080#frag",
		"http://:8080",
		"://proxy.example.com:8080",
	}
	for _, raw := range invalid {
		if err := ValidateProxyURL(raw); err == nil {
			t.Errorf("ValidateProxyURL(%q) = nil, want error", raw)
		}
	}
	if err := ValidateProxyURL("http://" + string(make([]byte, 600)) + ":8080"); err == nil {
		t.Error("overlong proxy URL should be rejected")
	}
}

func TestValidateProxyNoProxy(t *testing.T) {
	valid := []string{
		"",
		"internal.example.com",
		".example.com",
		"10.0.0.0/8",
		"192.168.1.1",
		"internal.example.com, .example.com, 10.0.0.0/8, 192.168.1.1",
		"a.example.com,,b.example.com",
	}
	for _, raw := range valid {
		if err := ValidateProxyNoProxy(raw); err != nil {
			t.Errorf("ValidateProxyNoProxy(%q) = %v, want nil", raw, err)
		}
	}
	invalid := []string{
		"-bad.example.com",
		"example..com",
		"10.0.0.0/33",
		"exa mple.com",
		".",
	}
	for _, raw := range invalid {
		if err := ValidateProxyNoProxy(raw); err == nil {
			t.Errorf("ValidateProxyNoProxy(%q) = nil, want error", raw)
		}
	}
}

func TestMaskProxyURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://user:secret@proxy.example.com:8080", "http://user:***@proxy.example.com:8080"},
		{"http://proxy.example.com:8080", "http://proxy.example.com:8080"},
		{"http://user@proxy.example.com:8080", "http://user@proxy.example.com:8080"},
		{"socks5://u:p@10.0.0.5:1080", "socks5://u:***@10.0.0.5:1080"},
		{"", ""},
	}
	for _, c := range cases {
		if got := MaskProxyURL(c.in); got != c.want {
			t.Errorf("MaskProxyURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMergeProxyURL(t *testing.T) {
	cases := []struct{ stored, submitted, want string }{
		{"http://user:secret@proxy.example.com:8080", "", "http://user:secret@proxy.example.com:8080"},
		{"http://user:secret@proxy.example.com:8080", "http://user:***@proxy.example.com:8080", "http://user:secret@proxy.example.com:8080"},
		{"http://user:secret@proxy.example.com:8080", "http://other:8080", "http://user:secret@other:8080"},
		{"http://user:secret@proxy.example.com:8080", "http://other:newpass@proxy.example.com:8080", "http://other:newpass@proxy.example.com:8080"},
		{"", "http://proxy.example.com:8080", "http://proxy.example.com:8080"},
		{"http://proxy.example.com:8080", "http://proxy.example.com:8080", "http://proxy.example.com:8080"},
	}
	for _, c := range cases {
		if got := MergeProxyURL(c.stored, c.submitted); got != c.want {
			t.Errorf("MergeProxyURL(%q, %q) = %q, want %q", c.stored, c.submitted, got, c.want)
		}
	}
}
