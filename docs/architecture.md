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
- **`internal/selfheal`**: the self-healing engine (Sprint 3). The checker hands it each report; it evicts crash-looping pods and cleans up evicted ones within strict limits, and records every action. See [self-healing.md](self-healing.md).
- **`internal/scaling`** (Sprint 4) will balance resources and scale nodes.
- **`configs/`**: Prometheus scrape and alert rules, Alertmanager routing to Slack, and the Grafana dashboard.
- **`deployments/`**: Dockerfile and Kubernetes manifests.

## Design decisions
- **Least privilege.** Monitoring needs only `get`, `list` and `watch` on nodes and pods. The extra permissions for self-healing (`delete` on pods, `create` on `pods/eviction`) are only used when `--self-heal` is on and can be removed from the role.
- **Detection is separate from action.** The checker only reports; the healer is a handler that consumes its reports. With self-healing off, the monitoring is safe to run anywhere.
- **Safe by default.** Self-healing is off unless enabled, and starts in dry-run mode.
- **Small footprint.** The checker makes two list calls per interval and requests 25m CPU and 32Mi memory, which supports the project's cost goal.
- **No secrets in the repo.** The Slack webhook is read from a mounted Secret file.
