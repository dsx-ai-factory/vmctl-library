# SPDX-License-Identifier: MIT
# T079 and T072 configure remote host PF namespaces directly, bypassing the suite's
# config_remote_nic / config_remote_arm_bridge helpers. Expose each host PF to
# its own physical uplink through the remote DPU, as those helpers normally do.
__vmctl_peer_pf_bridge() {
    local nic=$1 bridge=$2 pci=$3 pf=$4 port ofport error
    config_simple_bridge_with_rep 0 true "$bridge" "$nic"
    ovs_add_port ECPF 0 "$bridge" "$pci"
    for port in "pf$pf" "pf${pf}hpf"; do
        ofport=$(ovs-vsctl get Interface "$port" ofport) || return 1
        error=$(ovs-vsctl get Interface "$port" error) || return 1
        [[ $ofport =~ ^[1-9][0-9]*$ && $error == '[]' ]] || {
            err "Remote host PF peer port $port failed: $error"; return 1;
        }
    done
}
__vmctl_prepare_host_pf() {
    local nic=$1 pf pci quoted peer_tag
    case ${TESTNAME:-} in
        test-ovs-dpdk-illegal-offload-flow.sh) peer_tag=t079 ;;
        test-ovs-dpdk-hairpin-multiport-esw-mode.sh) peer_tag=t072 ;;
        *) return 0 ;;
    esac
    __vmctl_host_role || return 0
    if [[ $nic == "$NIC" ]]; then pf=0; pci=$BF_PCI
    elif [[ $nic == "$NIC2" ]]; then pf=1; pci=$BF_PCI2
    else return 0
    fi
    printf -v quoted '%q ' __vmctl_peer_pf_bridge "$nic" "$peer_tag-peer$pf" "$pci" "$pf"
    on_bf_exec "$quoted; [[ \${TEST_FAILED:-0} == 0 ]]"
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
}
