package repo

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
)

func TestSealOpenProjectProxy(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(key))

	proxyURL := "http://user:secret@proxy.example.com:8080"
	sealed, err := sealProjectProxy("proj-1", proxyURL)
	if err != nil {
		t.Fatalf("sealProjectProxy: %v", err)
	}
	if len(sealed) == 0 {
		t.Fatal("sealed proxy is empty")
	}
	opened, err := openProjectProxy("proj-1", sealed)
	if err != nil {
		t.Fatalf("openProjectProxy: %v", err)
	}
	if opened != proxyURL {
		t.Fatalf("openProjectProxy = %q, want %q", opened, proxyURL)
	}
	// The ciphertext is bound to the project: another project cannot open it.
	if _, err := openProjectProxy("proj-2", sealed); err == nil {
		t.Fatal("openProjectProxy with another project ID should fail")
	}
	// Tampering must fail.
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := openProjectProxy("proj-1", tampered); err == nil {
		t.Fatal("openProjectProxy with tampered ciphertext should fail")
	}
}

func TestSealProjectProxyWithoutKey(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", "")
	if _, err := sealProjectProxy("proj-1", "http://proxy.example.com:8080"); !errors.Is(err, ErrProjectCredentialKey) {
		t.Fatalf("sealProjectProxy without key = %v, want ErrProjectCredentialKey", err)
	}
	if _, err := openProjectProxy("proj-1", []byte("x")); !errors.Is(err, ErrProjectCredentialKey) {
		t.Fatalf("openProjectProxy without key = %v, want ErrProjectCredentialKey", err)
	}
}
