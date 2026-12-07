package engine

import (
	"context"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// invocationProxy loads a run's project proxy for freezing into a runner
// invocation. A missing project (or no proxy) means no proxy; dispatch never
// blocks on it.
func (e *Engine) invocationProxy(run domain.Run) (proxyURL, proxyNoProxy string) {
	return e.invocationProxyForProject(domain.RunProjectID(run, ""))
}

// invocationProxyForProject loads one project's proxy by ID.
func (e *Engine) invocationProxyForProject(projectID string) (proxyURL, proxyNoProxy string) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", ""
	}
	project, ok := e.repo.Project(projectID)
	if !ok {
		return "", ""
	}
	return strings.TrimSpace(project.ProxyURL), strings.TrimSpace(project.ProxyNoProxy)
}

// invocationProxyForRepository loads the proxy of the project owning a
// repository record.
func (e *Engine) invocationProxyForRepository(repositoryID string) (proxyURL, proxyNoProxy string) {
	repositoryID = strings.TrimSpace(repositoryID)
	if repositoryID == "" {
		return "", ""
	}
	repository, ok := e.repo.Repository(repositoryID)
	if !ok {
		return "", ""
	}
	return e.invocationProxyForProject(repository.ProjectID)
}

// withRunProjectProxy attaches the run's project proxy to ctx. Host-side
// git runs in the platform container, so unlike the runner path it cannot
// get the proxy from a frozen invocation; the engine attaches it directly
// (cf. runner_align.go). The project comes from the run's execution
// context, falling back to the workflow snapshot's project, mirroring the
// run-creation freeze in run_start.go. An empty proxy leaves ctx unchanged.
func (e *Engine) withRunProjectProxy(ctx context.Context, run domain.Run) context.Context {
	if proxyURL, noProxy := e.invocationProxyForProject(domain.RunProjectID(run, run.WorkflowSnapshot.ProjectID)); proxyURL != "" {
		return gitwork.WithProxy(ctx, proxyURL, noProxy)
	}
	return ctx
}

// applyInvocationProxy freezes the run's project proxy into an invocation
// built for checkout. A nil invocation or an empty proxy is a no-op.
func (e *Engine) applyInvocationProxy(run domain.Run, invocation *domain.RunnerInvocation) {
	if invocation == nil {
		return
	}
	if proxyURL, noProxy := e.invocationProxy(run); proxyURL != "" {
		invocation.ProxyURL = proxyURL
		invocation.ProxyNoProxy = noProxy
	}
}

// mergeProxyIntoEnvironment returns a copy of env with the project proxy
// filled in for keys the profile did not already set. The profile's explicit
// values always win, and the caller's map is never modified.
func mergeProxyIntoEnvironment(env map[string]string, proxyURL, noProxy string) map[string]string {
	vars := gitwork.ProxyEnvVars(proxyURL, noProxy)
	if len(vars) == 0 {
		return env
	}
	out := make(map[string]string, len(env)+len(vars))
	for key, value := range env {
		out[key] = value
	}
	for key, value := range vars {
		if _, exists := out[key]; !exists {
			out[key] = value
		}
	}
	return out
}
