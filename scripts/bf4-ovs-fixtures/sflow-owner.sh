# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Preserve CLI arguments and run the loopback collector on the OVS owner.
__vmctl_sflow_case() { [[ ${TESTNAME:-} == test-ovs-dpdk-sflow.sh ]] && __vmctl_host_role; }
__vmctl_sflow_vsctl() {
    if __vmctl_sflow_case; then
        __vmctl_remote_command command ovs-vsctl "$@"
    else
        __vmctl_sflow_original_vsctl "$@"
    fi
}
sflowtool() {
    if ! __vmctl_sflow_case; then command sflowtool "$@"; return; fi
    local token run_command stop_command transport rc
    read -r token < /proc/sys/kernel/random/uuid
    printf -v run_command '%q ' python3 /root/bf4-control-fixture/sflow-collector.py run "$token" "$@"
    printf -v stop_command '%q ' python3 /root/bf4-control-fixture/sflow-collector.py stop "$token"
    # The original backgrounds this function. Its PID remains the original
    # kill/wait target; terminate the matching remote instance before returning.
    trap 'on_bf "$stop_command"; kill "$transport" 2>/dev/null; wait "$transport" 2>/dev/null; exit 143' TERM INT
    on_bf "$run_command" &
    transport=$!
    wait "$transport"; rc=$?
    trap - TERM INT
    return "$rc"
}
__vmctl_sflow_install() {
    [[ ${TESTNAME:-} == test-ovs-dpdk-sflow.sh ]] || return 0
    local name=ovs-vsctl body
    # Integrate below the existing public CLI wrapper so its repeated install
    # hook cannot capture this wrapper and form a dispatch cycle.
    if declare -F __vmctl_upstream_hairpin_vsctl >/dev/null; then
        name=__vmctl_upstream_hairpin_vsctl
    fi
    declare -F "$name" >/dev/null || return 0
    body=$(declare -f "$name")
    [[ $body == *'__vmctl_sflow_vsctl "$@"'* ]] && return 0
    eval "${body/$name /__vmctl_sflow_original_vsctl }"
    eval "$name() { __vmctl_sflow_vsctl \"\$@\"; }"
}
__vmctl_sflow_previous=$(declare -f __vmctl_fixture_after_source)
eval "${__vmctl_sflow_previous/__vmctl_fixture_after_source /__vmctl_sflow_before_hook }"
__vmctl_fixture_after_source() {
    __vmctl_sflow_before_hook
    __vmctl_sflow_install
}
unset __vmctl_sflow_previous
