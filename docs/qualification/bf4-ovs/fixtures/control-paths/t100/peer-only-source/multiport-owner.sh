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
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
    __vmctl_install_multiport_owner
}
