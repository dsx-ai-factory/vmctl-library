# SPDX-License-Identifier: MIT
# miss2action creates this veth pair through bf_wrap on the DPU. The VF stays
# on the host, while the veth endpoint and its namespace belong to the DPU.
__vmctl_software_port() {
    [[ $1 == int0 || $1 == br-phy || $1 == veth0 || $1 == rep-veth0 ]] ||
        [[ ${TESTNAME:-} == test-ovs-dpdk-hairpin-vlan-geneve-ct.sh && $1 == vtap-br-phy ]]
}
ifconfig() {
    if __vmctl_host_role && __vmctl_software_port "${1:-}"; then
        if __vmctl_remote_command command ifconfig "$@"; then
            return 0
        else
            local rc=$?
            if [[ ${TESTNAME:-} == test-ovs-dpdk-hairpin-vlan-geneve-ct.sh && ${1:-} == vtap-br-phy ]]; then
                err "DPU vtap interface configuration failed"
            fi
            return "$rc"
        fi
    else
        command ifconfig "$@"
    fi
}
