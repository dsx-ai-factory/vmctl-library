# SPDX-License-Identifier: MIT
# BF host PFs do not own eswitch mode. Apply the original legacy-mode request
# on their DPU owner, then verify it, rather than accepting the host helper's skip.
__vmctl_enable_legacy() {
    local nic=${1:-$NIC} pci state
    if __vmctl_host_role && [[ $nic == "$NIC" || $nic == "$NIC2" ]]; then
        if [[ $nic == "$NIC2" ]]; then pci=$BF_PCI2; else pci=$BF_PCI; fi
        [[ $pci =~ ^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7]$ ]] || {
            err "Invalid DPU PCI address for legacy mode"; return 1;
        }
        on_bf "devlink dev eswitch set pci/$pci mode legacy" || {
            err "DPU legacy mode request failed"; return 1;
        }
        state=$(on_bf "devlink dev eswitch show pci/$pci") || {
            err "DPU legacy mode query failed"; return 1;
        }
        [[ $state == *'mode legacy '* ]] || {
            err "DPU legacy mode postcondition failed"; return 1;
        }
        debug "DPU eswitch owner confirmed $pci mode legacy"
    else
        __vmctl_upstream_enable_legacy "$@"
    fi
}
__vmctl_install_eswitch_owner() {
    declare -F enable_legacy >/dev/null || return 0
    local body
    body=$(declare -f enable_legacy)
    [[ $body == *'__vmctl_enable_legacy "$@"'* ]] && return 0
    eval "${body/enable_legacy /__vmctl_upstream_enable_legacy }"
    enable_legacy() { __vmctl_enable_legacy "$@"; }
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
    __vmctl_install_eswitch_owner
}
