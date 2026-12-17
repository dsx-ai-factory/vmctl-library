#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Publish the supplemental NVUE policy only after the lab network is active.
set -euo pipefail
directory=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
rate=$(<"$directory/ip2me-pps")
[[ $rate =~ ^[1-9][0-9]{1,4}$ && $rate -le 50000 ]] || {
  echo 'Invalid HBN ip2me packet rate' >&2
  exit 1
}
policy=nico-local-hbn-policy
namespace=${NICO_LOCAL_DPF_NAMESPACE:-dpf-operator-system}
tenant=("${NICO_LOCAL_DPU_KUBECTL_BIN:-/usr/local/libexec/nico-local-dpu-kubectl}" --request-timeout=15s)
# Keepalived needs a primary address before advertising the DPU API VIP.
# Use the same OOB subnet as the other NICo lab services.
address=$(python3 - "${NICO_DPF_K8S_API_VIP:?}" "${NICO_LOCAL_DHCP_BMC_ADDRESS:?}" <<'PYTHON'
import ipaddress
import sys
network = ipaddress.ip_interface(sys.argv[2]).network
ip = ipaddress.ip_address(sys.argv[1])
if ip not in network:
    sys.exit("DPF API address is outside the lab OOB network")
print(f"{ip}/{network.prefixlen}")
PYTHON
)
ip address replace "$address" dev "${NICO_DPF_DPU_INTERFACE:?}"
# The agent chart references an external ConfigMap in the DPU cluster.
# Its namespace may not exist yet before the first DPU enrolls.
patch=$(jq -cn --argjson rate "$rate" '{system:{"control-plane":{policer:{ip2me:{rate:$rate}}}}}')
deadline=$((SECONDS + 300))
# Bound the helper's host-cluster kubeconfig lookups as well as the tenant request.
while true; do
  remaining=$((deadline - SECONDS))
  if (( remaining <= 0 )); then
    echo "Timed out waiting for the DPU cluster API before publishing $policy in namespace $namespace." >&2
    exit 1
  fi
  if existing=$(timeout -k 2s "$remaining" "${tenant[@]}" get namespace "$namespace" --ignore-not-found -o name); then
    break
  fi
  remaining=$((deadline - SECONDS))
  if (( remaining > 0 )); then
    sleep "$((remaining < 5 ? remaining : 5))"
  fi
done
if [[ -z "$existing" ]]; then
  "${tenant[@]}" create namespace "$namespace" || "${tenant[@]}" get namespace "$namespace" >/dev/null
fi
"${tenant[@]}" create configmap "$policy" -n "$namespace" --from-literal="supplemental.json=$patch" \
  --dry-run=client -o yaml | "${tenant[@]}" apply -f -
