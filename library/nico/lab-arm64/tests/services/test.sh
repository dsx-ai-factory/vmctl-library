#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail
: "${VM_LIBRARY_TEST_VM_BINARY:?VM_LIBRARY_TEST_VM_BINARY is required}"
: "${VM_LIBRARY_TEST_STATE_DIR:?VM_LIBRARY_TEST_STATE_DIR is required}"
: "${VM_LIBRARY_TEST_HELPERS:?VM_LIBRARY_TEST_HELPERS is required}"
. "$VM_LIBRARY_TEST_HELPERS"

vm() {
  "$VM_LIBRARY_TEST_VM_BINARY" --state-dir "$VM_LIBRARY_TEST_STATE_DIR" "$@"
}

# The stack waits for first-boot readiness. Exercise the published APIs after
# launch using the same bounded service checks used by the assembled lab.
library_test_task "check published NICo lab services" \
  vm shell nico -- sudo /usr/local/libexec/nico-local-check-published-services

library_test_task "check DPF chart proxy reservation and TLS" \
  vm shell nico -- sudo bash -ec '
    kube() { /snap/bin/microk8s kubectl -n nico-system "$@"; }
    systemctl is-active --quiet nico-registry-renew.timer
    . /etc/vm/environment
    endpoint=${NICO_DPF_HELM_REPOSITORY#oci://}
    endpoint=${endpoint%%/*}
    proxy=nico-local-dpf-registry-proxy
    test "$(kube get service "$proxy" -o jsonpath="{.spec.ports[0].nodePort}")" = 32443
    kube rollout status "deployment/$proxy" --timeout=60s
    curl --fail --silent --show-error --max-time 10 \
      --cacert /var/lib/nico-local/dpf-registry/registry.crt \
      "https://${endpoint%:*}:32443/v2/" >/dev/null
  '
