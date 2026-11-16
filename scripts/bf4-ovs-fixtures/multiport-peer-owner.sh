# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Extend the existing bond dispatcher rather than layering on_remote wrappers.
# The split lab's peer wire ports belong to its DPU, including their bond.
if ! declare -F __vmctl_multiport_original_bond_peer_command >/dev/null; then
    __vmctl_multiport_peer_previous=$(declare -f __vmctl_bond_peer_command) || return
    eval "${__vmctl_multiport_peer_previous/__vmctl_bond_peer_command /__vmctl_multiport_original_bond_peer_command }"
    unset __vmctl_multiport_peer_previous
fi
__vmctl_bond_peer_command() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-multiport-esw-mode.sh ]] &&
        __vmctl_host_role &&
        [[ "$*" == *bond0* || "$*" == 'modprobe -q bonding' ]]; then
        on_remote_bf "$@"
    else
        __vmctl_multiport_original_bond_peer_command "$@"
    fi
}
