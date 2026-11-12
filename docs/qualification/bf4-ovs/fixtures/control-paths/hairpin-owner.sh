# SPDX-License-Identifier: MIT
# Preserve argv and DPU PCI ownership in the original multiport hairpin tests.
__vmctl_hairpin_test() {
    case ${TESTNAME:-} in
        test-ovs-dpdk-hairpin-multiport-esw-mode.sh|test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh) return 0 ;;
        *) return 1 ;;
    esac
}
__vmctl_hairpin_ofctl() {
    if __vmctl_hairpin_test && __vmctl_host_role; then
        local quoted
        printf -v quoted '%q ' command ovs-ofctl "$@"
        on_bf "$quoted"
    else
        __vmctl_upstream_hairpin_ofctl "$@"
    fi
}
__vmctl_hairpin_vsctl() {
    local arg
    local -a args=()
    for arg in "$@"; do
        if __vmctl_hairpin_test && __vmctl_host_role && [[ -n ${PCI:-} && -n ${BF_PCI:-} && $arg == "options:dpdk-devargs=$PCI,"* ]]; then
            arg="options:dpdk-devargs=$BF_PCI,${arg#*,}"
        fi
        args+=("$arg")
    done
    __vmctl_upstream_hairpin_vsctl "${args[@]}"
}
__vmctl_install_hairpin_owner() {
    local name body upstream wrapper
    for name in ovs-ofctl ovs-vsctl; do
        declare -F "$name" >/dev/null || continue
        body=$(declare -f "$name")
        if [[ $name == ovs-ofctl ]]; then
            upstream=__vmctl_upstream_hairpin_ofctl wrapper=__vmctl_hairpin_ofctl
        else
            upstream=__vmctl_upstream_hairpin_vsctl wrapper=__vmctl_hairpin_vsctl
        fi
        [[ $body == *"$wrapper"* ]] && continue
        eval "${body/$name /$upstream }"
        eval "$name() { $wrapper \"\$@\"; }"
    done
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
    __vmctl_install_dpdk_representor_selector
    __vmctl_install_multiport_owner
    __vmctl_install_tc_owner
    __vmctl_install_hairpin_owner
}
