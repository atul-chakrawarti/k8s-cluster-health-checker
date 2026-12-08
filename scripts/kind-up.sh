#!/usr/bin/env bash
# Create a local kind cluster, build the health checker image and deploy it.
set -euo pipefail

CLUSTER="${CLUSTER:-health-demo}"
IMAGE="${IMAGE:-k8s-cluster-health-checker:dev}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

for tool in kind kubectl docker; do
  command -v "$tool" >/dev/null || { echo "error: $tool is required" >&2; exit 1; }
done

if ! kind get clusters | grep -qx "$CLUSTER"; then
  kind create cluster --name "$CLUSTER" --wait 60s
fi

docker build -t "$IMAGE" -f "$ROOT/deployments/Dockerfile" "$ROOT"
kind load docker-image "$IMAGE" --name "$CLUSTER"

kubectl --context "kind-$CLUSTER" apply -k "$ROOT/deployments"
kubectl --context "kind-$CLUSTER" -n k8s-health rollout status deploy/health-checker --timeout=90s

echo
echo "Health checker is running. View its metrics with:"
echo "  kubectl --context kind-$CLUSTER -n k8s-health port-forward svc/health-checker 8080:8080"
echo "  curl localhost:8080/metrics | grep k8s_health"
