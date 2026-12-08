# Self-healing

The self-healing engine acts on problems found by the health checker. It is **off by default**, and when switched on it starts in **dry-run mode**, which records what it would do without changing the cluster.

## What it does
| Problem | Action | Condition |
|---|---|---|
| Evicted pod (`PodEvicted`) | Delete the pod | Only after it is older than `--heal-evicted-ttl` (default 10m), so the eviction message stays available for debugging. |
| Crash-looping pod (`CrashLoopBackOff`) | Evict the pod through the eviction API, so its controller recreates it | The pod has a controller, a container has restarted at least `--heal-crashloop-min-restarts` times (default 5), and the workload is within its restart budget. |

Everything else (node problems, image pull errors, pods stuck pending, failed Job pods) is reported but **never acted on**, because restarting would not help or would destroy evidence.

## Safety guardrails
- **Dry-run by default.** Actions are logged and listed at `/actions` with result `dry-run`. Set `--dry-run=false` to let the healer act.
- **Eviction API, not delete.** Restarts go through the eviction API, which respects PodDisruptionBudgets. If a budget blocks the eviction the result is `blocked` and nothing is lost.
- **Controller required.** A pod with no owning controller would be gone for good if deleted, so it is never evicted.
- **Restart budget.** At most `--heal-max-restarts-per-hour` (default 3) evictions per workload per hour, so a bad release is not restarted forever.
- **Cycle limit.** At most `--heal-max-actions` (default 10) actions per health check.
- **Excluded namespaces.** `kube-system`, `kube-public` and `kube-node-lease` are never touched. Change them with `--heal-exclude-namespaces`.
- **Re-check before acting.** The pod is fetched again and only acted on if the problem still exists.
- **Exact target.** Actions carry the pod's UID, so a replacement pod that reuses the name is never hit by mistake.
- **Opt-out.** Annotate a pod (or its pod template) with `selfheal.k8s-health/skip: "true"` to exclude it.

## Audit trail
Every action is recorded three ways:
- a structured log line (`self-healing action`), and `self-healing skipped` lines that say why the healer held back;
- the Prometheus counters `k8s_selfheal_actions_total{action,reason,result}` and `k8s_selfheal_skipped_total{reason}`;
- the `/actions` endpoint, which returns the most recent 200 actions as JSON, newest first, for the dashboard.

Possible results: `applied`, `dry-run`, `blocked` (refused by a PodDisruptionBudget) and `failed`.

## Flags
| Flag | Default | Meaning |
|---|---|---|
| `--self-heal` | `false` | Enable the healer. |
| `--dry-run` | `true` | Only record actions. |
| `--heal-exclude-namespaces` | `kube-system,kube-public,kube-node-lease` | Namespaces never touched. |
| `--heal-max-actions` | `10` | Actions per health check. |
| `--heal-max-restarts-per-hour` | `3` | Evictions per workload per hour. |
| `--heal-evicted-ttl` | `10m` | Age before an evicted pod is deleted. |
| `--heal-crashloop-min-restarts` | `5` | Restarts needed before a crash-looping pod is evicted. |

## Permissions
The ClusterRole in `deployments/rbac.yaml` adds `delete` on pods and `create` on `pods/eviction`. Kubernetes RBAC cannot limit `delete` to evicted pods, so the restriction is enforced in code. Remove those two rules if you only want monitoring.

## Trying it
```bash
./scripts/kind-up.sh
./scripts/simulate-failures.sh
kubectl -n k8s-health port-forward svc/health-checker 8080:8080
curl -s localhost:8080/actions        # dry-run entries for crasher and evicted-sim
```
Then edit the Deployment to `--dry-run=false` and watch the pods being handled. Note that `bare-crasher` is correctly left alone because it has no controller.
