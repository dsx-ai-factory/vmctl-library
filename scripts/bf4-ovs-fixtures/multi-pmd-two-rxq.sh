# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Lab setup: provision two receive queues for the original two-PMD test.
__vmctl_two_rxq_install() {
    [[ ${TESTNAME:-} == test-ovs-dpdk-multi-pmd.sh ]] || return 0
    declare -F restart_openvswitch_nocheck >/dev/null || return 0
    local body
    body=$(declare -f restart_openvswitch_nocheck)
    [[ $body == *'__vmctl_two_rxq_restart "$@"'* ]] && return 0
    eval "${body/restart_openvswitch_nocheck /__vmctl_two_rxq_original_restart }"
    restart_openvswitch_nocheck() { __vmctl_two_rxq_restart "$@"; }
}
__vmctl_two_rxq_restart() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-multi-pmd.sh ]] && __vmctl_host_role; then
        ovs-vsctl --timeout=10 set Interface pf0 options:n_rxq=2 -- set Interface pf0vf0 options:n_rxq=2 || return
    fi
    __vmctl_two_rxq_original_restart "$@"
}
__vmctl_two_rxq_previous=$(declare -f __vmctl_fixture_after_source)
eval "${__vmctl_two_rxq_previous/__vmctl_fixture_after_source /__vmctl_two_rxq_before_hook }"
__vmctl_fixture_after_source() {
    __vmctl_two_rxq_before_hook
    __vmctl_two_rxq_install
}
unset __vmctl_two_rxq_previous
