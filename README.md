# Kubernetes Cluster Health Checker and Auto-Healing

Automated health monitoring and self-healing tool for Kubernetes clusters — detects and resolves common issues (failed pods, unresponsive nodes) with minimal manual intervention, backed by real-time alerting and a monitoring dashboard.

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
├── cmd/                  # Entry points (binaries)
├── internal/
│   ├── healthcheck/      # Cluster, node and pod health monitoring
│   ├── selfheal/         # Auto-remediation logic
│   └── scaling/          # Node scaling and resource balancing
├── configs/
│   ├── prometheus/
│   ├── alertmanager/
│   └── grafana/
├── deployments/          # Kubernetes manifests
├── scripts/              # Helper scripts
└── docs/                 # Documentation
```

## Sprints
| Sprint | Focus | Owner |
|---|---|---|
| 1 | Project Setup & Cluster Access | Atul |
| 2 | Health Monitoring Module | Suchi |
| 3 | Self-Healing Mechanisms | Abhinav |
| 4 | Node Scaling & Resource Balancing | Atul & Abhinav |
| 5 | Alerting & Notifications | H Raj |
| 6 | Dashboard & Documentation | H Raj |

See `docs/` for full documentation.

## License
Released under the [MIT License](LICENSE).
