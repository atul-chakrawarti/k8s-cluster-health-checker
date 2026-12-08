# Architecture

```
                 +-----------------------+
 Kubernetes API  |  health-checker (Go)  |   /metrics    +------------+
 (nodes, pods) <-+  internal/healthcheck  +-------------> | Prometheus |
                 |  checks every 30s     |               +-----+------+
                 +-----------------------+                     |
                                                  alert rules  |   dashboards
                                                +--------------+-----------+
                                                v                          v
                                          Alertmanager                  Grafana
                                                |
                                                v
                                              Slack
```

## Components
- **`cmd/healthchecker`**: the binary. Builds a Kubernetes client (kubeconfig or in-cluster), runs the checker on a timer, and serves metrics and probe endpoints.
- **`internal/healthcheck`**: the monitoring module.
  - `nodes.go` and `pods.go` are pure functions that turn API objects into `Issue` values, so they are easy to unit test.
  - `checker.go` lists nodes and pods, builds a `Report` and runs the loop.
  - `metrics.go` publishes each `Report` to Prometheus. Gauges are reset every cycle so resolved issues disappear.
- **`internal/selfheal`** (Sprint 3) and **`internal/scaling`** (Sprint 4) will act on the issues the checker reports.
- **`configs/`**: Prometheus scrape and alert rules, Alertmanager routing to Slack, and the Grafana dashboard.
- **`deployments/`**: Dockerfile and Kubernetes manifests.

## Design decisions
- **Read-only first.** The service account can only `get`, `list` and `watch` nodes and pods. Write permissions will be added in Sprint 3, scoped to the specific actions needed.
- **Detection is separate from action.** The checker only reports; remediation will consume its reports. This keeps the monitoring safe to run anywhere.
- **Small footprint.** The checker makes two list calls per interval and requests 25m CPU and 32Mi memory, which supports the project's cost goal.
- **No secrets in the repo.** The Slack webhook is read from a mounted Secret file.
