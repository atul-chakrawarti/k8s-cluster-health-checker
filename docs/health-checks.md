# Health checks and metrics reference

## Checks
The checker lists nodes and pods every interval and reports an issue for each problem it finds.

### Node checks
| Kind | Severity | Raised when |
|---|---|---|
| `NodeNotReady` | critical | The `Ready` condition is `False` or `Unknown`, or missing. |
| `NodeNetworkUnavailable` | critical | `NetworkUnavailable` is `True`. |
| `NodeMemoryPressure` | warning | `MemoryPressure` is `True`. |
| `NodeDiskPressure` | warning | `DiskPressure` is `True`. |
| `NodePIDPressure` | warning | `PIDPressure` is `True`. |

### Pod checks
| Kind | Severity | Raised when |
|---|---|---|
| `CrashLoopBackOff` | critical | A container is waiting in `CrashLoopBackOff`. |
| `ImagePullBackOff` | warning | A container is waiting in `ImagePullBackOff` or `ErrImagePull`. |
| `HighRestarts` | warning | A container's restart count reaches `--restart-threshold` (and it is not already crash looping). |
| `PodEvicted` | warning | The pod failed with reason `Evicted`. |
| `PodFailed` | warning | The pod is in phase `Failed` for any other reason. |
| `PodPendingTooLong` | warning | The pod has been `Pending` longer than `--pending-timeout`. |
| `PodNotReady` | warning | The pod is `Running` but not Ready, and no more specific issue applies. |

Pods that have `Succeeded` (for example finished Jobs) and pods that are terminating are not reported.

## Prometheus metrics
| Metric | Type | Labels | Description |
|---|---|---|---|
| `k8s_health_nodes` | gauge | `status` (`ready`, `not_ready`) | Nodes by readiness. |
| `k8s_health_pods` | gauge | `phase` | Pods by phase. |
| `k8s_health_issues` | gauge | `kind`, `severity` | Open issues. Series disappear when an issue is resolved. |
| `k8s_health_last_check_timestamp_seconds` | gauge | none | Unix time of the last successful check. |
| `k8s_health_check_errors_total` | counter | none | Checks that failed, for example when the API server was unreachable. |

## Alerts
Defined in `configs/prometheus/alerts.yml`: `HealthCheckerDown`, `HealthCheckStale`, `NodeNotReady`, `NodeNetworkUnavailable`, `NodeUnderPressure`, `PodsCrashLooping`, `PodsFailingToStart` and `PodsEvictedOrFailed`. Critical alerts route to Slack with a shorter wait and repeat interval than warnings.

## HTTP endpoints
- `/metrics` Prometheus metrics
- `/healthz` liveness: always `200` while the process runs
- `/readyz` readiness: `200` once the first health check has completed
