# Contributing

## Workflow
1. Create a branch from `main`: `feature/<short-name>` or `fix/<short-name>`.
2. Keep commits small, with messages in the imperative mood ("Add node condition check").
3. Open a pull request using the template and make sure CI passes before merging.

## Standards
- **Language:** Go for the core service; Python only for scripts and data processing under `scripts/`.
- **Formatting and linting:** `make fmt` and `make lint` must be clean (`.golangci.yml`, `.editorconfig`).
- **Tests:** table-driven unit tests; use the `client-go` fake clientset instead of a live cluster.
- **Self-healing safety:** every remediation action must support dry-run, log what it did and why, and be rate-limited.
- **Secrets:** never commit kubeconfigs, tokens or Slack webhooks. Read them from environment variables or Kubernetes Secrets.
- **Docs:** update `docs/` whenever behaviour, configuration or alerts change.

## Layout
See the Project Structure section of the README.
