# SPDX-License-Identifier: MIT
# The inverse multiport test addresses remote host PFs directly, bypassing the
# suite's normal remote Arm bridge helper. Supply the two independent peer paths.
__vmctl_config_mpesw() {
    __vmctl_upstream_config_mpesw "$@" || return
    [[ ${TESTNAME:-} == test-ovs-dpdk-multiport-esw-inverse.sh ]] || return 0
    __vmctl_host_role || return 0
    local pf nic pci quoted
    for pf in 0 1; do
        if [[ $pf == 0 ]]; then nic=$REMOTE_BF_NIC; pci=$BF_PCI
        else nic=$REMOTE_BF_NIC2; pci=$BF_PCI2
        fi
        printf -v quoted '%q ' __vmctl_peer_pf_bridge "$nic" "t100-peer$pf" "$pci" "$pf"
        on_remote_bf_exec "$quoted; [[ \${TEST_FAILED:-0} == 0 ]]" || {
            err "Remote multiport host PF peer setup failed"; return 1;
        }
    done
}
__vmctl_install_multiport_owner() {
    declare -F config_mpesw >/dev/null || return 0
    local body
    body=$(declare -f config_mpesw)
    [[ $body == *'__vmctl_config_mpesw "$@"'* ]] && return 0
    eval "${body/config_mpesw /__vmctl_upstream_config_mpesw }"
    config_mpesw() { __vmctl_config_mpesw "$@"; }
}
# Cleanup addresses the same DPU uplinks/representors used by local OVS.
# Keep unrelated host-device cleanup on the original host executor.
__vmctl_tc_dpu_owner_test() {
    case ${TESTNAME:-} in
        test-ovs-dpdk-multiport-esw-inverse.sh|test-ovs-dpdk-hairpin-multiport-esw-mode.sh|test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh) return 0 ;;
        *) return 1 ;;
    esac
}
__vmctl_reset_tc() {
    if ! __vmctl_tc_dpu_owner_test || ! __vmctl_host_role; then
        __vmctl_upstream_reset_tc "$@"; return
    fi
    local nic target quoted
    for nic in "$@"; do
        target=$nic
        if [[ $nic == "$NIC" ]]; then target=$BF_NIC
        elif [[ $nic == "$NIC2" ]]; then target=$BF_NIC2
        elif [[ $nic != "$REP" && $nic != "${REP2:-}" ]]; then
            __vmctl_upstream_reset_tc "$nic" || return
            continue
        fi
        printf -v quoted '%q ' __vmctl_upstream_reset_tc "$target"
        on_bf_exec "TEST_FAILED=0; $quoted; [[ \${TEST_FAILED:-0} == 0 ]]" || {
            err "DPU qdisc cleanup failed"; return 1;
        }
    done
}
__vmctl_install_tc_owner() {
    declare -F reset_tc >/dev/null || return 0
    local body
    body=$(declare -f reset_tc)
    [[ $body == *'__vmctl_reset_tc "$@"'* ]] && return 0
    eval "${body/reset_tc /__vmctl_upstream_reset_tc }"
    reset_tc() { __vmctl_reset_tc "$@"; }
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
    __vmctl_install_multiport_owner
    __vmctl_install_tc_owner
}
