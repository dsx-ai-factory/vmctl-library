# SPDX-License-Identifier: MIT
# Explicitly select PF1's VF on this dual-PF BF fixture. A bare VF index defaults
# to PF0 in the installed OVS/DPDK attachment lookup despite the PF1 PCI BDF.
__vmctl_ovs_add_port() {
    local bridge=$1 port=$2 type=$3 opts=${4:-} vf
    if { is_bf_host || is_bf; } && [[ $type == dpdk && $port =~ ^pf1vf([0-9]+)$ ]]; then
        vf=${BASH_REMATCH[1]}
        if [[ -n ${BF_PCI2:-} && $opts == *"dpdk-devargs=$BF_PCI2,"* ]]; then
            opts=${opts/",representor=[$vf]"/",representor=pf1vf$vf"}
        fi
    fi
    if { is_bf_host || is_bf; } && [[ $type == dpdk && $port == pf1hpf
         && -n ${BF_PCI2:-} && $opts == *"dpdk-devargs=$BF_PCI2,"* ]]; then
        opts=${opts/",representor=[65535]"/",representor=pf1vf65535"}
    fi
    __vmctl_upstream_ovs_add_port "$bridge" "$port" "$type" "$opts"
}
__vmctl_install_dpdk_representor_selector() {
    declare -F __ovs_add_port >/dev/null || return 0
    local body
    body=$(declare -f __ovs_add_port)
    [[ $body == *'__vmctl_ovs_add_port "$@"'* ]] && return 0
    eval "${body/__ovs_add_port /__vmctl_upstream_ovs_add_port }"
    __ovs_add_port() { __vmctl_ovs_add_port "$@"; }
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
}
