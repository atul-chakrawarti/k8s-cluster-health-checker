# Getting started

## Prerequisites
- Go 1.24+
- Docker, [kind](https://kind.sigs.k8s.io/) and `kubectl` (for the local demo)

## Run locally against any cluster
```bash
go mod tidy                 # first time only: downloads dependencies and writes go.sum
go run ./cmd/healthchecker --kubeconfig ~/.kube/config
```
In another terminal:
```bash
curl -s localhost:8080/metrics | grep k8s_health
curl -s localhost:8080/readyz
```

### Flags
| Flag | Default | Meaning |
|---|---|---|
| `--kubeconfig` | empty | Kubeconfig path. Empty uses `KUBECONFIG`, `~/.kube/config`, or the in-cluster service account. |
| `--namespace` | empty | Limit pod checks to one namespace. Empty checks all namespaces. |
| `--interval` | `30s` | Time between health checks. |
| `--metrics-addr` | `:8080` | Address for `/metrics`, `/healthz` and `/readyz`. |
| `--restart-threshold` | `5` | Flag containers that restarted this many times. `0` disables. |
| `--pending-timeout` | `5m` | Flag pods pending longer than this. `0` disables. |
| `--self-heal` | `false` | Enable self-healing (dry-run unless `--dry-run=false`). See [self-healing.md](self-healing.md) for all `--heal-*` flags. |

## Run the full demo on kind
```bash
./scripts/kind-up.sh              # creates a cluster, builds the image, deploys the checker
./scripts/simulate-failures.sh    # creates crashing, unpullable and unschedulable pods
kubectl -n k8s-health port-forward svc/health-checker 8080:8080
curl -s localhost:8080/metrics | grep k8s_health_issues
./scripts/kind-down.sh            # tear everything down
```

## Development
```bash
make fmt vet test      # format, vet and run unit tests
make lint              # requires golangci-lint
make docker            # build the container image
```
Unit tests use the client-go fake clientset, so they need no cluster.

## Prometheus, Alertmanager and Grafana
- Scrape config: `configs/prometheus/prometheus.yml`
- Alert rules: `configs/prometheus/alerts.yml`
- Alert routing to Slack: `configs/alertmanager/alertmanager.yml`. The Slack webhook URL is read from a mounted Secret file and must never be committed.
- Dashboard: import `configs/grafana/dashboards/cluster-health.json` in Grafana and choose your Prometheus data source.
