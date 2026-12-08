#!/usr/bin/env bash
# Create broken workloads in a "demo" namespace so the health checker has
# something to detect. Run "simulate-failures.sh clean" to remove them.
set -euo pipefail

CLUSTER="${CLUSTER:-health-demo}"
KUBECTL=(kubectl --context "kind-$CLUSTER")

if [[ "${1:-}" == "clean" ]]; then
  "${KUBECTL[@]}" delete namespace demo --ignore-not-found
  exit 0
fi

"${KUBECTL[@]}" create namespace demo --dry-run=client -o yaml | "${KUBECTL[@]}" apply -f -

# A container that exits immediately: ends up in CrashLoopBackOff.
"${KUBECTL[@]}" -n demo run crasher --image=busybox:1.36 --restart=Always -- sh -c 'exit 1'

# An image that does not exist: ErrImagePull / ImagePullBackOff.
"${KUBECTL[@]}" -n demo run bad-image --image=registry.invalid/does-not-exist:latest --restart=Always

# A pod that cannot be scheduled: stays Pending.
"${KUBECTL[@]}" -n demo run unschedulable --image=busybox:1.36 --restart=Always \
  --overrides='{"spec":{"nodeSelector":{"no-such-label":"true"}}}' -- sleep 3600

echo "Created crasher, bad-image and unschedulable in namespace demo."
echo "Within a few minutes the checker should report CrashLoopBackOff, ImagePullBackOff and PodPendingTooLong."
