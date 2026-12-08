# Kubernetes Cluster Health Checker and Auto-Healing

Automated health monitoring and self-healing tool for Kubernetes clusters — detects and resolves common issues (failed pods, unresponsive nodes) with minimal manual intervention, backed by real-time alerting and a monitoring dashboard.

## Status
| Sprint | Focus | Status |
|---|---|---|
| 1 | Project setup and cluster access | Done |
| 2 | Health monitoring module | Done |
| 3 | Self-healing mechanisms (pod recovery) | Done (dry-run by default) |
| 4 | Node scaling and resource balancing | Planned |
| 5 | Alerting and notifications | Alert rules and Slack routing drafted |
| 6 | Dashboard and documentation | Dashboard drafted |

## Quick start
```bash
go mod tidy                                   # first time only
go run ./cmd/healthchecker --kubeconfig ~/.kube/config
curl -s localhost:8080/metrics | grep k8s_health
```
For a full local demo on kind, see [docs/getting-started.md](docs/getting-started.md).

## What it checks
- **Nodes:** not ready, network unavailable, memory, disk and PID pressure.
- **Pods:** CrashLoopBackOff, image pull failures, high restart counts, evicted or failed pods, pods stuck pending, running pods that are not ready.

Results are exposed as Prometheus metrics and logged as structured JSON. See [docs/health-checks.md](docs/health-checks.md) for the full reference.

## What it fixes
With `--self-heal`, it deletes evicted pods after a grace period and restarts crash-looping pods (through the eviction API, so PodDisruptionBudgets are respected). It is **dry-run by default**, never touches system namespaces or pods without a controller, limits restarts per workload, and records every action at `/actions`, in logs and in metrics. See [docs/self-healing.md](docs/self-healing.md).

## Team
- Atul Chakrawarti — Infrastructure & Cluster Lead
- Suchi — Health Monitoring & Metrics
- Abhinav Mishra — Self-Healing Engine
- H Raj — Alerting, Dashboard & Docs

## Tech Stack
Go · Python · Kubernetes API · Prometheus · Grafana · Alertmanager · Slack API · Docker

## Project Structure
```
.
├── cmd/
│   └── healthchecker/    # Entry point
├── internal/
│   ├── healthcheck/      # Cluster, node and pod health monitoring
│   ├── selfheal/         # Auto-remediation with guardrails and audit log
│   └── scaling/          # Node scaling and resource balancing (planned)
├── configs/
│   ├── prometheus/       # Scrape config and alert rules
│   ├── alertmanager/     # Alert routing to Slack
│   └── grafana/          # Dashboards
├── deployments/          # Dockerfile and Kubernetes manifests
├── scripts/              # Local demo and failure simulation
└── docs/                 # Documentation
```

## Documentation
- [Getting started](docs/getting-started.md)
- [Architecture](docs/architecture.md)
- [Health checks and metrics reference](docs/health-checks.md)
- [Self-healing](docs/self-healing.md)

## Contributing
See [CONTRIBUTING.md](CONTRIBUTING.md).

## License
Released under the [MIT License](LICENSE).
