# SPDX-License-Identifier: MIT
# miss2action creates this veth pair through bf_wrap on the DPU. The VF stays
# on the host, while the veth endpoint and its namespace belong to the DPU.
__vmctl_software_port() {
    [[ $1 == int0 || $1 == br-phy || $1 == veth0 || $1 == rep-veth0 ]]
}
ifconfig() {
    if __vmctl_host_role && __vmctl_software_port "${1:-}"; then
        __vmctl_remote_command command ifconfig "$@"
    else
        command ifconfig "$@"
    fi
}
