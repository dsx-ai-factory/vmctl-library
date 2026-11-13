#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/hairpin-owner.sh"
__vmctl_host_role() { [[ $role == host ]]; }
on_bf() { eval "$1"; }
command() {
    [[ $1 == ovs-ofctl ]]
    shift
    remote_args=("$@")
    return "$remote_rc"
}
ovs-ofctl() { old_args=("$@"); return 0; }
ovs-vsctl() { vs_args=("$@"); return 0; }
role=host remote_rc=0
PCI=0000:09:00.0 BF_PCI=0000:08:00.0
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh
__vmctl_install_hairpin_owner
__vmctl_install_hairpin_owner
rule='in_port=pf1,ip actions=IN_PORT'
ovs-ofctl add-flow br-phy "$rule"
[[ ${#remote_args[@]} == 3 && ${remote_args[2]} == "$rule" ]]
remote_rc=9
if ovs-ofctl add-flow br-phy "$rule"; then exit 1; else [[ $? == 9 ]]; fi
ovs-vsctl add-port br-phy pf1 -- set interface pf1 type=dpdk "options:dpdk-devargs=$PCI,dv_xmeta_en=4,representor=pf1"
[[ ${vs_args[8]} == options:dpdk-devargs=0000:08:00.0,dv_xmeta_en=4,representor=pf1 ]]
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
remote_rc=0
ovs-ofctl add-flow br-phy 'in_port=pf0,ip actions=pf1'
[[ ${remote_args[2]} == 'in_port=pf0,ip actions=pf1' ]]
TESTNAME=test-ovs-dpdk-hairpin-pf-2-pf-basic.sh
ovs-ofctl add-flow br-phy 'ip,in_port=pf0vf0 actions=pf0'
[[ ${#remote_args[@]} == 3 && ${remote_args[2]} == 'ip,in_port=pf0vf0 actions=pf0' ]]
TESTNAME=other-test.sh
ovs-ofctl add-flow br-phy "$rule"
[[ ${old_args[2]} == "$rule" ]]
ovs-vsctl "options:dpdk-devargs=$PCI,dv_xmeta_en=4,representor=pf1"
[[ ${vs_args[0]} == "options:dpdk-devargs=$PCI,dv_xmeta_en=4,representor=pf1" ]]
role=dpu TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
ovs-vsctl "options:dpdk-devargs=$PCI,dv_xmeta_en=4,representor=pf1"
[[ ${vs_args[0]} == "options:dpdk-devargs=$PCI,dv_xmeta_en=4,representor=pf1" ]]
echo 'PASS: hairpin OpenFlow argv, failure propagation, host-to-DPU PCI mapping and role/test guards'
