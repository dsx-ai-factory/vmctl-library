# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Split-host lab ownership for the original local OVS mode-cycle case.
__vmctl_local_ovs_clean() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-toggle-legacy.sh ]] && __vmctl_host_role; then
        echo '[local-ovs-owner] clean local DPU OVS'
        on_bf_exec __start_clean_openvswitch || return
        __ovs_used=1
    else
        __vmctl_local_ovs_original_start_clean_openvswitch "$@"
    fi
}
__vmctl_local_ovs_mode() {
    local operation=$1; shift
    if [[ ${TESTNAME:-} != test-ovs-dpdk-toggle-legacy.sh ]] || ! __vmctl_host_role; then
        "__vmctl_local_ovs_original_$operation" "$@"; return
    fi
    local nic=${1:-$NIC} target mode code quoted
    case "$nic" in
        "$NIC") target=$BF_NIC ;;
        "$NIC2") target=$BF_NIC2 ;;
        *) "__vmctl_local_ovs_original_$operation" "$@"; return ;;
    esac
    if [[ $operation == enable_legacy ]]; then mode=legacy; else mode=switchdev; fi
    code='from pathlib import Path;import subprocess,sys,json;nic,mode=sys.argv[1:];pci=(Path("/sys/class/net")/nic/"device").resolve().name;cmd=["devlink","dev","eswitch","set","pci/"+pci,"mode",mode];print("[local-ovs-owner] "+json.dumps({"nic":nic,"pci":pci,"command":cmd}),flush=True);sys.exit(subprocess.run(cmd).returncode)'
    printf -v quoted '%q ' python3 -c "$code" "$target" "$mode"
    on_bf "$quoted" || err "Failed to set mode $mode"
}
__vmctl_local_ovs_install() {
    [[ ${TESTNAME:-} == test-ovs-dpdk-toggle-legacy.sh ]] || return 0
    local name body
    for name in start_clean_openvswitch enable_legacy enable_switchdev; do
        declare -F "$name" >/dev/null || continue
        body=$(declare -f "$name")
        [[ $body == *'__vmctl_local_ovs_'* ]] && continue
        eval "${body/$name /__vmctl_local_ovs_original_$name }"
        case "$name" in
            start_clean_openvswitch) start_clean_openvswitch() { __vmctl_local_ovs_clean "$@"; } ;;
            enable_legacy) enable_legacy() { __vmctl_local_ovs_mode enable_legacy "$@"; } ;;
            enable_switchdev) enable_switchdev() { __vmctl_local_ovs_mode enable_switchdev "$@"; } ;;
        esac
    done
}
__vmctl_local_ovs_previous=$(declare -f __vmctl_fixture_after_source)
eval "${__vmctl_local_ovs_previous/__vmctl_fixture_after_source /__vmctl_local_ovs_before_hook }"
__vmctl_fixture_after_source() {
    __vmctl_local_ovs_before_hook
    __vmctl_local_ovs_install
}
unset __vmctl_local_ovs_previous
