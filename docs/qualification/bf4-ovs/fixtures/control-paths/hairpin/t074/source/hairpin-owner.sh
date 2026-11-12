# SPDX-License-Identifier: MIT
# Preserve argv and DPU PCI ownership in the original multiport hairpin tests.
__vmctl_hairpin_test() {
    case ${TESTNAME:-} in
        test-ovs-dpdk-hairpin-multiport-esw-mode.sh|test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh|test-ovs-dpdk-hairpin-pf-2-pf-basic.sh|test-ovs-dpdk-hairpin-vlan-geneve-ct.sh) return 0 ;;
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
# T073 runs validation on the remote host. Carry its failure flag back to the
# initiating test, which otherwise continues to a false local TEST PASSED.
__vmctl_hairpin_remote_exec() {
    local code="$*" rc
    if [[ ${TESTNAME:-} == test-ovs-dpdk-hairpin-pf-2-pf-basic.sh && $code == *config_remote* && $code == *verify_ping* && $code == *generate_traffic* ]] && __vmctl_host_role; then
        if __vmctl_upstream_hairpin_remote_exec "$code; __vmctl_validation_rc=\$?; [[ \$__vmctl_validation_rc == 0 && \${TEST_FAILED:-0} == 0 ]]"; then
            return 0
        else
            rc=$?
            TEST_FAILED=1
            return "$rc"
        fi
    fi
    __vmctl_upstream_hairpin_remote_exec "$@"
}
# T072 uses host PF namespaces after disabling remote SR-IOV. Return those PFs
# before generic cleanup accesses root interfaces, then clean the actual ports.
__vmctl_restore_hairpin_pfs() {
    local ns nic
    for ns in ns0 ns1; do
        if [[ $ns == ns0 ]]; then nic=$NIC; else nic=$NIC2; fi
        if command ip link show dev "$nic" >/dev/null 2>&1; then continue; fi
        command ip -n "$ns" link set dev "$nic" netns 1 || {
            err "Failed to restore T072 host PF $nic from $ns"; return 1;
        }
    done
}
__vmctl_hairpin_cleanup_mpesw() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-hairpin-multiport-esw-mode.sh ]] && __vmctl_host_role; then
        on_remote_exec 'TEST_FAILED=0; __vmctl_restore_hairpin_pfs && [[ ${TEST_FAILED:-0} == 0 ]]' || {
            err "Remote T072 host PF namespace cleanup failed"; return 1;
        }
    fi
    __vmctl_upstream_hairpin_cleanup_mpesw "$@"
}
__vmctl_hairpin_cleanup() {
    if [[ ${TESTNAME:-} == test-ovs-dpdk-hairpin-multiport-esw-mode.sh ]] && __vmctl_host_role && [[ ! -e /sys/class/net/${VF:-} ]]; then
        local VF=$NIC VF2=$NIC2
        __vmctl_upstream_hairpin_cleanup "$@"
    else
        __vmctl_upstream_hairpin_cleanup "$@"
    fi
}
__vmctl_install_hairpin_owner() {
    local name body upstream wrapper
    for name in ovs-ofctl ovs-vsctl cleanup_mpesw __cleanup on_remote_exec; do
        declare -F "$name" >/dev/null || continue
        body=$(declare -f "$name")
        case $name in
            ovs-ofctl) upstream=__vmctl_upstream_hairpin_ofctl wrapper=__vmctl_hairpin_ofctl ;;
            ovs-vsctl) upstream=__vmctl_upstream_hairpin_vsctl wrapper=__vmctl_hairpin_vsctl ;;
            cleanup_mpesw) upstream=__vmctl_upstream_hairpin_cleanup_mpesw wrapper=__vmctl_hairpin_cleanup_mpesw ;;
            __cleanup) upstream=__vmctl_upstream_hairpin_cleanup wrapper=__vmctl_hairpin_cleanup ;;
            on_remote_exec) upstream=__vmctl_upstream_hairpin_remote_exec wrapper=__vmctl_hairpin_remote_exec ;;
        esac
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
