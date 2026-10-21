#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
example_dir=$(cd -- "$(dirname -- "$0")/../.." && pwd)
source <(sed -n '/^configure_rdma_namespace() {/,/^}/p' "$example_dir/build/install-kubernetes.sh")
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
configure_rdma_namespace "$fixture/kubelet.service.d"
# Regeneration is idempotent and retains unrelated kubelet configuration.
printf 'retained\n' >"$fixture/kubelet.service.d/other.conf"
configure_rdma_namespace "$fixture/kubelet.service.d"
grep -Fxq retained "$fixture/kubelet.service.d/other.conf"
grep -Fxq '[Service]' "$fixture/kubelet.service.d/20-rdma-netns.conf"
grep -Fxq 'ExecStartPre=/usr/bin/rdma system set netns exclusive' "$fixture/kubelet.service.d/20-rdma-netns.conf"
if configure_rdma_namespace /dev/null/impossible 2>/dev/null; then
  echo 'RDMA configuration write failure was ignored' >&2; exit 1
fi
