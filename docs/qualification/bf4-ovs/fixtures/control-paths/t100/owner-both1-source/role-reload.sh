# SPDX-License-Identifier: MIT
# common.sh is sourced twice by some originals. The second source replaces the
# x86-emulation role predicates without running __setup_common again.
__vmctl_restore_control_roles() {
    [[ ${__COMMON_SH:-0} == 1 ]] || return 0
    if [[ -e /sys/bus/pci/devices/0000:09:00.0 && -n ${BF_IP:-} ]]; then
        is_bf_host() { [[ -e /sys/bus/pci/devices/0000:09:00.0 && -n ${BF_IP:-} ]]; }
        is_bf() { [[ -e /sys/bus/pci/devices/0000:08:00.0 && ! -e /sys/bus/pci/devices/0000:09:00.0 ]]; }
        # Preserve the already configured BF wrappers, including the fixture's
        # stable-endpoint executor. Do not rerun common-bf setup or reset hardware.
        if [[ -z ${__vmctl_control_wrappers:-} ]]; then
            __vmctl_control_wrappers=$(declare -f bf_wrap bf_wrap_exec remote_bf_wrap remote_bf_wrap_exec on_bf_exec)
        else
            eval "$__vmctl_control_wrappers"
        fi
    fi
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
}
