#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/namespace-owner.sh"
trap - RETURN
__vmctl_host_role() { return 0; }
__vmctl_remote_command() { return 0; }
on_bf_exec() { return 1; }
err() { TEST_FAILED=1; }
config_ns() { host_device=$2; }
generate_traffic() { host_traffic=1; }
__vmctl_install_namespace_owner
__vmctl_install_traffic_owner
TEST_FAILED=0
if config_ns ns0 int0 1.1.1.7; then echo 'remote setup failure was masked' >&2; exit 1; fi
[[ $TEST_FAILED == 1 ]]
config_ns ns2 enp9s0f0v0 1.1.1.9
[[ $host_device == enp9s0f0v0 ]]
__vmctl_dpu_ns[ns0]=1
__vmctl_dpu_ns[ns1]=1
TEST_FAILED=0
if generate_traffic local 1.1.1.7 ns1 false; then echo 'remote traffic failure was masked' >&2; exit 1; fi
[[ $TEST_FAILED == 1 ]]
unset '__vmctl_dpu_ns[ns1]'
generate_traffic local 1.1.1.7 ns1 false
[[ $host_traffic == 1 ]]
echo 'PASS: DPU failures propagate; VF and mixed-endpoint traffic stay local'
