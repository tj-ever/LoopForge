package engine

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// TestLocalCheckoutCarriesProjectProxy proves the host-side first clone in
// prepareRepositories runs git with the run's project proxy in the child
// process environment (and without any proxy variables when the project has
// no proxy). A fake git on PATH records every invocation's environment and
// delegates to the real git, so the clone itself runs for real against a
// local file:// fixture repository; no network is involved and the proxy URL
// used here carries no credentials.
func TestLocalCheckoutCarriesProjectProxy(t *testing.T) {
	// Saving a project proxy seals it with the platform credential key.
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	// The child environment must not inherit proxy variables from the test
	// process: only the project proxy may appear.
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy"} {
		t.Setenv(key, "")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is required for the checkout test")
	}
	e, store := retryEngine(t)
	if err := store.PutProject(domain.Project{ID: "proxy-checkout-p1", Name: "p1", ProxyURL: "http://proxy.example.com:8080", ProxyNoProxy: "internal.example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "proxy-checkout-p2", Name: "p2"}); err != nil {
		t.Fatal(err)
	}
	bare := localCheckoutFixture(t, realGit)

	cases := []struct {
		name      string
		run       domain.Run
		wantProxy bool
	}{
		{
			name:      "project proxy from execution context",
			run:       domain.Run{ID: "proxy-checkout-r1", ExecutionContext: domain.TelemetryContext{ProjectID: "proxy-checkout-p1"}, WorkflowSnapshot: domain.WorkflowDefinition{ProjectID: "proxy-checkout-p1"}},
			wantProxy: true,
		},
		{
			name:      "workflow project fallback",
			run:       domain.Run{ID: "proxy-checkout-r2", ExecutionContext: domain.TelemetryContext{}, WorkflowSnapshot: domain.WorkflowDefinition{ProjectID: "proxy-checkout-p1"}},
			wantProxy: true,
		},
		{
			name:      "no proxy configured",
			run:       domain.Run{ID: "proxy-checkout-r3", ExecutionContext: domain.TelemetryContext{ProjectID: "proxy-checkout-p2"}, WorkflowSnapshot: domain.WorkflowDefinition{ProjectID: "proxy-checkout-p2"}},
			wantProxy: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "git-env.log")
			installFakeGit(t, realGit, logPath)
			ctx := e.withRunProjectProxy(context.Background(), tc.run)
			workspace := t.TempDir()
			rc := domain.RepositoryContext{RepositoryID: "proxy-checkout-repo", Name: "repo", CloneURL: "file://" + bare, BaseBranch: "master"}
			if err := prepareRepositories(ctx, workspace, []domain.RepositoryContext{rc}); err != nil {
				t.Fatalf("prepareRepositories: %v", err)
			}
			if _, err := os.Stat(filepath.Join(workspace, "hello.txt")); err != nil {
				t.Fatalf("checkout did not produce hello.txt: %v", err)
			}
			env := cloneEnv(t, logPath, bare)
			if tc.wantProxy {
				for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
					if env[key] != "http://proxy.example.com:8080" {
						t.Fatalf("clone env %s = %q, want proxy URL (env: %v)", key, env[key], env)
					}
				}
				if env["NO_PROXY"] != "internal.example.com,localhost,127.0.0.1" || env["no_proxy"] != "internal.example.com,localhost,127.0.0.1" {
					t.Fatalf("clone env NO_PROXY = %q / no_proxy = %q", env["NO_PROXY"], env["no_proxy"])
				}
			} else {
				for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy", "NO_PROXY", "no_proxy"} {
					if strings.TrimSpace(env[key]) != "" {
						t.Fatalf("clone env %s = %q, want no proxy variable", key, env[key])
					}
				}
			}
		})
	}
}

// localCheckoutFixture builds a bare repository with one commit on master
// and returns its path.
func localCheckoutFixture(t *testing.T, realGit string) string {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	runRealGit(t, realGit, "init", "--bare", "-b", "master", bare)
	work := filepath.Join(t.TempDir(), "work")
	runRealGit(t, realGit, "clone", "-q", bare, work)
	if err := os.WriteFile(filepath.Join(work, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runRealGit(t, realGit, "-C", work, "add", "hello.txt")
	runRealGit(t, realGit, "-C", work, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "init")
	runRealGit(t, realGit, "-C", work, "push", "-q", "origin", "master")
	return bare
}

func runRealGit(t *testing.T, realGit string, args ...string) {
	t.Helper()
	if out, err := exec.Command(realGit, args...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// installFakeGit puts a recording git shim first on PATH. The shim appends
// each invocation's arguments and environment to logPath, then delegates to
// the real git so the checkout behaves exactly as usual.
func installFakeGit(t *testing.T, realGit, logPath string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"printf '=== %s\\n' \"$*\" >> \"$LOOPFORGE_FAKE_GIT_LOG\"\n" +
		"env >> \"$LOOPFORGE_FAKE_GIT_LOG\"\n" +
		"printf '%s\\n' '---' >> \"$LOOPFORGE_FAKE_GIT_LOG\"\n" +
		"exec \"$LOOPFORGE_REAL_GIT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOPFORGE_FAKE_GIT_LOG", logPath)
	t.Setenv("LOOPFORGE_REAL_GIT", realGit)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// cloneEnv returns the environment of the git clone invocation against bare
// recorded in the fake-git log.
func cloneEnv(t *testing.T, logPath, bare string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read fake git log: %v", err)
	}
	var block []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "=== ") {
			block = nil
			if strings.Contains(line, "clone") && strings.Contains(line, bare) {
				block = []string{}
			}
			continue
		}
		if block == nil {
			continue
		}
		if line == "---" {
			break
		}
		block = append(block, line)
	}
	if block == nil {
		t.Fatalf("no clone of %s in fake git log:\n%s", bare, data)
	}
	env := map[string]string{}
	for _, line := range block {
		if k, v, ok := strings.Cut(line, "="); ok {
			env[k] = v
		}
	}
	return env
}
