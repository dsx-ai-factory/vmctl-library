#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/multiport-owner.sh"
__vmctl_host_role() { return 0; }
REMOTE_BF_NIC=p0 REMOTE_BF_NIC2=p1 BF_PCI=0000:08:00.0 BF_PCI2=0000:08:00.1
config_mpesw() { upstream_calls=$((upstream_calls+1)); }
__vmctl_install_multiport_owner
__vmctl_install_multiport_owner
upstream_calls=0 remote_calls=0
on_remote_bf_exec() { remote_calls=$((remote_calls+1)); commands+="$1"; }
commands=''
TESTNAME=other-test.sh
config_mpesw
[[ $upstream_calls == 1 && $remote_calls == 0 ]]
TESTNAME=test-ovs-dpdk-multiport-esw-inverse.sh
config_mpesw
[[ $remote_calls == 2 && $commands == *'t100-peer0'* && $commands == *'t100-peer1'* ]]
err() { TEST_FAILED=1; }
on_remote_bf_exec() { return 1; }
TEST_FAILED=0
if config_mpesw; then exit 1; fi
[[ $TEST_FAILED == 1 ]]
__vmctl_upstream_config_mpesw() { return 7; }
if config_mpesw; then exit 1; else [[ $? == 7 ]]; fi
echo 'PASS: original setup retained, peer setup scoped to T100, both PF paths requested, remote/upstream failures propagate'

# Remote snapshots may carry an earlier test failure; cleanup must measure its
# own command while retaining the initiating test's failure state.
NIC=p0 NIC2=p1 BF_NIC=p0 BF_NIC2=p1 REP=eth0 REP2=eth2
reset_tc() { local_calls+=("$*"); }
__vmctl_install_tc_owner
__vmctl_install_tc_owner
local_calls=() dpu_calls=()
on_bf_exec() { dpu_calls+=("$1"); }
TESTNAME=other-test.sh
reset_tc p0 eth0
[[ ${#local_calls[@]} == 1 && ${#dpu_calls[@]} == 0 ]]
TESTNAME=test-ovs-dpdk-multiport-esw-inverse.sh
TEST_FAILED=1
reset_tc p0 p1 eth0 eth2 host-vf
[[ ${#dpu_calls[@]} == 4 && ${local_calls[1]} == host-vf && $TEST_FAILED == 1 ]]
for command in "${dpu_calls[@]}"; do
    [[ $command == 'TEST_FAILED=0; '* ]]
done
for TESTNAME in test-ovs-dpdk-hairpin-multiport-esw-mode.sh test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh; do
    before=${#dpu_calls[@]}
    reset_tc p0 eth0
    [[ ${#dpu_calls[@]} == $((before+2)) ]]
done
TESTNAME=test-ovs-dpdk-multiport-esw-inverse.sh
# Execute the transmitted command with an inherited failure and then with an
# actual cleanup failure. Neither result may erase the initiating failure.
__vmctl_upstream_reset_tc() { :; }
on_bf_exec() { ( eval "$1" ); }
reset_tc eth0
[[ $TEST_FAILED == 1 ]]
__vmctl_upstream_reset_tc() { err "qdisc failure"; }
if reset_tc eth0; then exit 1; fi
__vmctl_host_role() { return 1; }
__vmctl_upstream_reset_tc() { local_calls+=("$*"); }
reset_tc eth0
[[ ${local_calls[2]} == eth0 ]]
echo 'PASS: qdisc owner routing, test/role guards, inherited failure isolation and real cleanup failure propagation'
