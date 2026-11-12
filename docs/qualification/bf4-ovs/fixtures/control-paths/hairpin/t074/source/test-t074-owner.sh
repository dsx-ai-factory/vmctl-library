#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/hairpin-owner.sh"
. "$(dirname "$0")/veth-owner.sh"
role=host TESTNAME=test-ovs-dpdk-hairpin-vlan-geneve-ct.sh
__vmctl_host_role() { [[ $role == host ]]; }
__vmctl_remote_command() { remote_args=("$@"); return "$remote_rc"; }
command() { local_args=("$@"); }
remote_rc=0
ifconfig vtap-br-phy 7.7.7.7/24 up
[[ ${remote_args[*]} == 'command ifconfig vtap-br-phy 7.7.7.7/24 up' ]]
err() { TEST_FAILED=1; }
remote_rc=8 TEST_FAILED=0
if ifconfig vtap-br-phy 7.7.7.7/24 up; then exit 1; else [[ $? == 8 ]]; fi
[[ $TEST_FAILED == 1 ]]
role=dpu
ifconfig vtap-br-phy 7.7.7.7/24 up
[[ ${local_args[*]} == 'ifconfig vtap-br-phy 7.7.7.7/24 up' ]]
role=host TESTNAME=other-test.sh
ifconfig vtap-br-phy 7.7.7.7/24 up
[[ ${local_args[*]} == 'ifconfig vtap-br-phy 7.7.7.7/24 up' ]]
__vmctl_software_port int0
__vmctl_software_port rep-veth0
TESTNAME=test-ovs-dpdk-hairpin-vlan-geneve-ct.sh
__vmctl_hairpin_test
ovs-ofctl() { :; }
on_bf() { eval "transport_args=($1)"; }
__vmctl_install_hairpin_owner
ovs-ofctl add-flow br-int 'table=0,tcp,ct_state=-trk,actions=ct(zone=5, table=1)'
[[ ${#transport_args[@]} == 5 && ${transport_args[4]} == 'table=0,tcp,ct_state=-trk,actions=ct(zone=5, table=1)' ]]
echo 'PASS: T074 vtap DPU ownership, local/unrelated guards, setup failure propagation and intact CT OpenFlow argument'
