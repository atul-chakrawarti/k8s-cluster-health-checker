#!/usr/bin/env bash
# Create broken workloads in a "demo" namespace so the health checker and the
# self-healing engine have something to work on.
# Run "simulate-failures.sh clean" to remove them.
set -euo pipefail

CLUSTER="${CLUSTER:-health-demo}"
KUBECTL=(kubectl --context "kind-$CLUSTER")

if [[ "${1:-}" == "clean" ]]; then
  "${KUBECTL[@]}" delete namespace demo --ignore-not-found
  exit 0
fi

"${KUBECTL[@]}" create namespace demo --dry-run=client -o yaml | "${KUBECTL[@]}" apply -f -

# A Deployment whose container exits immediately: CrashLoopBackOff. Because it
# has a controller, self-healing is allowed to restart its pods.
"${KUBECTL[@]}" -n demo create deployment crasher --image=busybox:1.36 -- sh -c 'exit 1'

# A bare pod that crashes: detected, but self-healing never touches pods
# without a controller.
"${KUBECTL[@]}" -n demo run bare-crasher --image=busybox:1.36 --restart=Always -- sh -c 'exit 1'

# An image that does not exist: ErrImagePull / ImagePullBackOff (reported only).
"${KUBECTL[@]}" -n demo run bad-image --image=registry.invalid/does-not-exist:latest --restart=Always

# A pod that cannot be scheduled: stays Pending (reported only).
"${KUBECTL[@]}" -n demo run unschedulable --image=busybox:1.36 --restart=Always \
  --overrides='{"spec":{"nodeSelector":{"no-such-label":"true"}}}' -- sleep 3600

# An evicted pod: an unscheduled pod whose status is patched to look evicted.
"${KUBECTL[@]}" -n demo run evicted-sim --image=busybox:1.36 --restart=Never \
  --overrides='{"spec":{"nodeSelector":{"no-such-label":"true"}}}' -- sleep 3600
"${KUBECTL[@]}" -n demo patch pod evicted-sim --subresource=status --type=merge \
  -p '{"status":{"phase":"Failed","reason":"Evicted","message":"simulated eviction"}}'

echo "Created in namespace demo: crasher (Deployment), bare-crasher, bad-image, unschedulable, evicted-sim."
echo
echo "Within a few minutes the checker reports CrashLoopBackOff, ImagePullBackOff and PodPendingTooLong."
echo "With --self-heal enabled, see what the healer did or would do:"
echo "  kubectl -n k8s-health port-forward svc/health-checker 8080:8080"
echo "  curl -s localhost:8080/actions"
