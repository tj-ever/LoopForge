package engine

import (
	"encoding/base64"
	"testing"

	"agentflow/internal/domain"
)

func TestMergeProxyIntoEnvironment(t *testing.T) {
	env := map[string]string{"FOO": "bar", "HTTP_PROXY": "http://profile:3128"}
	out := mergeProxyIntoEnvironment(env, "http://proxy.example.com:8080", "internal.example.com")
	// The profile's explicit HTTP_PROXY wins; the proxy only fills the rest.
	if out["HTTP_PROXY"] != "http://profile:3128" {
		t.Fatalf("HTTP_PROXY = %q, want profile value", out["HTTP_PROXY"])
	}
	if out["HTTPS_PROXY"] != "http://proxy.example.com:8080" {
		t.Fatalf("HTTPS_PROXY = %q", out["HTTPS_PROXY"])
	}
	if out["NO_PROXY"] != "internal.example.com,localhost,127.0.0.1" {
		t.Fatalf("NO_PROXY = %q", out["NO_PROXY"])
	}
	if out["FOO"] != "bar" {
		t.Fatalf("FOO = %q", out["FOO"])
	}
	// The input map is never modified.
	if _, ok := env["HTTPS_PROXY"]; ok {
		t.Fatal("input env map was modified")
	}
	// An empty proxy leaves the environment untouched (same map).
	if got := mergeProxyIntoEnvironment(env, "", ""); len(got) != len(env) {
		t.Fatalf("empty proxy should leave env untouched: %v", got)
	}
	// A nil profile environment starts from the proxy alone.
	out = mergeProxyIntoEnvironment(nil, "socks5://10.0.0.5:1080", "")
	if out["ALL_PROXY"] != "socks5://10.0.0.5:1080" || out["NO_PROXY"] != "localhost,127.0.0.1" {
		t.Fatalf("nil env merge = %v", out)
	}
}

// TestRunCreationFreezesProjectProxyIntoSandboxSnapshot covers the local
// (Compose) execution path: the run-creation freeze in
// startWorkflowDefinitionSeeded merges the run's project proxy into the
// snapshot profile environment, so the sandbox inherits it without any
// runner dispatch involved.
func TestRunCreationFreezesProjectProxyIntoSandboxSnapshot(t *testing.T) {
	// Saving a project proxy seals it with the platform credential key.
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	e, store := retryEngine(t)
	start := func(t *testing.T, projectID, profileID, workflowID string, profileEnv map[string]string, executionContext domain.TelemetryContext) domain.Run {
		t.Helper()
		if err := store.PutSandbox(domain.SandboxProfile{ID: profileID, Name: profileID, ProjectID: projectID, Driver: domain.SandboxDriverNative, Environment: profileEnv}); err != nil {
			t.Fatal(err)
		}
		if err := store.PutWorkflow(domain.WorkflowDefinition{ID: workflowID, Name: workflowID, ProjectID: projectID, SandboxProfileID: profileID}); err != nil {
			t.Fatal(err)
		}
		run, err := e.StartWithExecutionContext(workflowID, "test", domain.RepositoryContext{}, executionContext)
		if err != nil {
			t.Fatal(err)
		}
		if run.WorkflowSnapshot.SandboxSnapshot == nil {
			t.Fatal("run has no sandbox snapshot")
		}
		return run
	}

	// 1. Project proxy lands in the frozen snapshot.
	if err := store.PutProject(domain.Project{ID: "proxy-p1", Name: "p1", ProxyURL: "http://proxy.example.com:8080", ProxyNoProxy: "internal.example.com"}); err != nil {
		t.Fatal(err)
	}
	run := start(t, "proxy-p1", "proxy-sandbox-1", "proxy-wf-1", nil, domain.TelemetryContext{ProjectID: "proxy-p1"})
	env := run.WorkflowSnapshot.SandboxSnapshot.Profile.Environment
	if env["HTTP_PROXY"] != "http://proxy.example.com:8080" || env["HTTPS_PROXY"] != "http://proxy.example.com:8080" || env["http_proxy"] != "http://proxy.example.com:8080" {
		t.Fatalf("snapshot env missing proxy: %v", env)
	}
	if env["NO_PROXY"] != "internal.example.com,localhost,127.0.0.1" {
		t.Fatalf("NO_PROXY = %q", env["NO_PROXY"])
	}
	// The asset library profile must not be mutated by the freeze.
	if stored, ok := store.Sandbox("proxy-sandbox-1"); !ok {
		t.Fatal("sandbox profile gone")
	} else if _, ok := stored.Environment["HTTP_PROXY"]; ok {
		t.Fatalf("library profile was mutated: %v", stored.Environment)
	}

	// 2. A profile key set explicitly wins over the project proxy.
	if err := store.PutProject(domain.Project{ID: "proxy-p2", Name: "p2", ProxyURL: "http://proxy.example.com:8080"}); err != nil {
		t.Fatal(err)
	}
	run = start(t, "proxy-p2", "proxy-sandbox-2", "proxy-wf-2", map[string]string{"HTTP_PROXY": "http://profile:3128"}, domain.TelemetryContext{ProjectID: "proxy-p2"})
	env = run.WorkflowSnapshot.SandboxSnapshot.Profile.Environment
	if env["HTTP_PROXY"] != "http://profile:3128" {
		t.Fatalf("explicit profile HTTP_PROXY lost: %v", env)
	}
	if env["HTTPS_PROXY"] != "http://proxy.example.com:8080" {
		t.Fatalf("proxy did not fill missing keys: %v", env)
	}

	// 3. No proxy configured: the snapshot is untouched.
	if err := store.PutProject(domain.Project{ID: "proxy-p3", Name: "p3"}); err != nil {
		t.Fatal(err)
	}
	run = start(t, "proxy-p3", "proxy-sandbox-3", "proxy-wf-3", nil, domain.TelemetryContext{ProjectID: "proxy-p3"})
	env = run.WorkflowSnapshot.SandboxSnapshot.Profile.Environment
	if _, ok := env["HTTP_PROXY"]; ok {
		t.Fatalf("no-proxy run gained proxy env: %v", env)
	}

	// 4. The workflow's own project is the fallback when the execution
	// context carries no project (private LOOP started without one).
	run = start(t, "proxy-p1", "proxy-sandbox-4", "proxy-wf-4", nil, domain.TelemetryContext{})
	env = run.WorkflowSnapshot.SandboxSnapshot.Profile.Environment
	if env["HTTP_PROXY"] != "http://proxy.example.com:8080" {
		t.Fatalf("workflow-project fallback missed the proxy: %v", env)
	}
}
