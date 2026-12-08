#!/usr/bin/env bash
# Delete the local kind cluster created by kind-up.sh.
set -euo pipefail

CLUSTER="${CLUSTER:-health-demo}"
kind delete cluster --name "$CLUSTER"
