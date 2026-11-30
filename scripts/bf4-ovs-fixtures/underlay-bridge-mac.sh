# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Split host/DPU lab setup for the original tunnel flow-split tests.
__vmctl_flow_split_tunnel_ip() {
    if __vmctl_host_role && [[ ${2:-} == br-phy ]] &&
        [[ ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan.sh ||
           ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan-ipv6.sh ]]; then
        local pci nic mac
        mac=${__vmctl_flow_split_bridge_mac:-}
        if [[ -z $mac ]]; then
            pci=$(get_pf_pci) || return
            nic=$(get_pf_nic "$pci") || return
            mac=$(bf_wrap cat "/sys/class/net/$nic/address") || return
        fi
        [[ $mac =~ ^([[:xdigit:]]{2}:){5}[[:xdigit:]]{2}$ ]] || return 1
        __vmctl_remote_command command ovs-vsctl --timeout=10 set Bridge br-phy "other_config:hwaddr=$mac" || return
    fi
    __vmctl_flow_split_original_tunnel_ip "$@"
}
# Load after the existing fixture entrypoint. Scoped deployments restore the
# original fixture bytes; original test cleanup removes the temporary bridge.
# No OpenFlow rule, test assertion, physical MAC, or packet is modified.
# The IPv6 case configures OVS on its peer through on_remote_exec, while its
# original rule reads that peer's host REMOTE_NIC MAC. Carry that identity to
# remote bridge setup rather than substituting the peer DPU port's address.
__vmctl_flow_split_remote_exec() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan-ipv6.sh ]] && __vmctl_host_role; then
        local mac quoted
        mac=$(on_remote cat "/sys/class/net/$REMOTE_NIC/address") || return
        [[ $mac =~ ^([[:xdigit:]]{2}:){5}[[:xdigit:]]{2}$ ]] || return 1
        printf -v quoted '%q' "$mac"
        __vmctl_flow_split_original_remote_exec "__vmctl_flow_split_bridge_mac=$quoted; $*"
    else
        __vmctl_flow_split_original_remote_exec "$@"
    fi
}
__vmctl_flow_split_install() {
    [[ ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan.sh ||
       ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan-ipv6.sh ]] || return 0
    declare -F config_local_tunnel_ip >/dev/null || return 0
    local body
    body=$(declare -f config_local_tunnel_ip)
    [[ $body == *'__vmctl_flow_split_tunnel_ip "$@"'* ]] && return 0
    eval "${body/config_local_tunnel_ip /__vmctl_flow_split_original_tunnel_ip }"
    config_local_tunnel_ip() { __vmctl_flow_split_tunnel_ip "$@"; }
    if [[ ${TESTNAME:-} == test-ovs-dpdk-flow-split-vxlan-ipv6.sh ]] &&
        declare -F on_remote_exec >/dev/null; then
        body=$(declare -f on_remote_exec)
        if [[ $body != *'__vmctl_flow_split_remote_exec "$@"'* ]]; then
            eval "${body/on_remote_exec /__vmctl_flow_split_original_remote_exec }"
            on_remote_exec() { __vmctl_flow_split_remote_exec "$@"; }
        fi
    fi
}
__vmctl_flow_split_previous=$(declare -f __vmctl_fixture_after_source)
eval "${__vmctl_flow_split_previous/__vmctl_fixture_after_source /__vmctl_flow_split_before_hook }"
__vmctl_fixture_after_source() {
    __vmctl_flow_split_before_hook
    __vmctl_flow_split_install
}
unset __vmctl_flow_split_previous
