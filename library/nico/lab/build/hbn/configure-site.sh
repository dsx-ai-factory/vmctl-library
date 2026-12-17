#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Called at image construction and launch, after site-config writers and before NICo starts.
# Does not publish charts, restart workloads or patch DPF/Argo-owned objects.
set -euo pipefail
image_build=false
if [[ ${1:-} == --image-build ]]; then
  image_build=true
  shift
fi
[[ $# == 0 ]] || { echo 'Usage: configure-site.sh [--image-build]' >&2; exit 2; }
directory=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
kubectl=${NICO_LOCAL_KUBECTL_BIN:-/snap/microk8s/current/kubectl}
kubeconfig=${NICO_LOCAL_KUBECONFIG:-/var/snap/microk8s/current/credentials/client.config}
kube() { "$kubectl" --kubeconfig "$kubeconfig" --request-timeout=30s "$@"; }
rate=$(<"$directory/ip2me-pps")
[[ $rate =~ ^[1-9][0-9]{1,4}$ && $rate -le 50000 ]] || {
  echo 'Invalid HBN ip2me packet rate' >&2
  exit 1
}
policy=nico-local-hbn-policy
# Packer has no route to the DPU cluster. Enable the chart reference only
# at launch, after the lab network is configured and before NICo starts.
selection=()
if ! "$image_build" && [[ -n ${NICO_DPF_DPU_INTERFACE:-} ]]; then
  selection+=(--policy-configmap "$policy")
fi
# Materialize the validated result before any write: a failed filter must not
# produce a partial apply. Preserve resourceVersion for concurrency checking.
configured=$(kube get configmap nico-api-site-config-files -n nico-system -o json |
  python3 "$directory/select-chart.py" "${selection[@]}")
printf '%s\n' "$configured" | kube replace -f - >/dev/null
echo 'Selected stock doca-hbn 3.4.0 in NICo site configuration; NICo must read it at startup.'
