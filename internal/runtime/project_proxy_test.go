package runtime

import (
	"context"
	"testing"
)

func TestProxySecretEnv(t *testing.T) {
	profile := map[string]string{
		"HTTP_PROXY": "http://user:secret@proxy.example.com:8080",
		"http_proxy": "http://proxy.example.com:8080",
		"NO_PROXY":   "localhost",
	}
	commandEnv := map[string]string{
		// No credentials: stays a plain environment variable.
		"HTTPS_PROXY": "https://proxy.example.com:3128",
	}
	got := proxySecretEnv(profile, commandEnv)
	if len(got) != 1 || got["HTTP_PROXY"] != "http://user:secret@proxy.example.com:8080" {
		t.Fatalf("proxySecretEnv = %v", got)
	}
	// Command values win over the profile.
	got = proxySecretEnv(profile, map[string]string{"HTTP_PROXY": "http://other:pass@proxy.example.com:8080"})
	if got["HTTP_PROXY"] != "http://other:pass@proxy.example.com:8080" {
		t.Fatalf("command env should win: %v", got)
	}
	if got := proxySecretEnv(nil, nil); len(got) != 0 {
		t.Fatalf("empty env = %v", got)
	}
}

func TestProjectCommandEnvironmentProxySecret(t *testing.T) {
	cmd, err := projectCommandEnvironment(context.Background(), CommandSpec{}, map[string]string{
		"HTTP_PROXY": "http://user:secret@proxy.example.com:8080",
		"FOO":        "bar",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.projectCredentialEnv["HTTP_PROXY"] != "http://user:secret@proxy.example.com:8080" {
		t.Fatalf("projectCredentialEnv = %v", cmd.projectCredentialEnv)
	}
}
