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
.
{cmd,internal
{cmd,internal/{healthcheck,selfheal,scaling},configs
{cmd,internal/{healthcheck,selfheal,scaling},configs/{prometheus,alertmanager,grafana},docs,scripts,deployments}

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
