#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
here=$(dirname "$0")
. "$here/namespace-owner.sh"
trap - RETURN
. "$here/host-pf-peer.sh"
__vmctl_host_role() { return 0; }
NIC=p0 NIC2=p1 BF_PCI=0000:08:00.0 BF_PCI2=0000:08:00.1
calls=0
on_bf_exec() { calls=$((calls+1)); code=$1; }
TESTNAME=another-test.sh
__vmctl_prepare_host_pf p0
[[ $calls == 0 ]]
TESTNAME=test-ovs-dpdk-illegal-offload-flow.sh
__vmctl_prepare_host_pf enp9s0f1v0
[[ $calls == 0 ]]
__vmctl_prepare_host_pf p1
[[ $calls == 1 && $code == *'__vmctl_peer_pf_bridge p1 t079-peer1 0000:08:00.1 1 '* ]]
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
__vmctl_prepare_host_pf p0
[[ $calls == 2 && $code == *'__vmctl_peer_pf_bridge p0 t072-peer0 0000:08:00.0 0 '* ]]
__vmctl_prepare_host_pf p1
[[ $calls == 3 && $code == *'__vmctl_peer_pf_bridge p1 t072-peer1 0000:08:00.1 1 '* ]]
__vmctl_prepare_host_pf enp9s0f1v0
[[ $calls == 3 ]]
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh
__vmctl_prepare_host_pf p1
[[ $calls == 3 ]]
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
# Failure must stop namespace placement and set the initiator's failure flag.
on_bf_exec() { return 1; }
err() { TEST_FAILED=1; }
__vmctl_upstream_config_ns() { upstream_called=1; }
TEST_FAILED=0 upstream_called=0
if __vmctl_config_ns ns1 p1 1.1.1.4; then exit 1; fi
[[ $TEST_FAILED == 1 && $upstream_called == 0 ]]
echo 'PASS: peer setup is scoped to T079/T072, VFs stay local, PF1 uses its own DPU port, remote failure stops namespace setup'
