#!/bin/bash
# Copyright (c) 2023-2026, Nubificus LTD
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Create a pod, wait until it finishes and check its result.
# Usage: run_pod.sh <manifest> <text expected in the logs>

set -euo pipefail

manifest=$1
expected=$2

pod=$(kubectl create -f "$manifest" -o name)

# "kubectl wait" can not wait for one of two phases, and a failed pod never
# becomes Succeeded, so poll the phase for up to 3 minutes.
phase=""
for _ in $(seq 90); do
  phase=$(kubectl get "$pod" -o jsonpath='{.status.phase}') || true
  case "$phase" in
    Succeeded | Failed) break ;;
  esac
  sleep 2
done

kubectl describe "$pod" || true
echo "=== Logs of $pod ==="
logs=$(kubectl logs "$pod") || true
echo "$logs"

if [ "$phase" != "Succeeded" ]; then
  echo "$pod did not succeed, its phase is: ${phase:-unknown}" >&2
  exit 1
fi
if ! grep -qF -- "$expected" <<< "$logs"; then
  echo "\"$expected\" is not in the logs of $pod" >&2
  exit 1
fi
