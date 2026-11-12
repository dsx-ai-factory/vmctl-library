# SPDX-License-Identifier: MIT
# DPU physical-uplink test: SR-IOV configuration belongs to the attached host.
. /root/bf4-control-fixture/control-fixture.sh
__t083_parent_body=$(declare -f __vmctl_fixture_after_source)
eval "${__t083_parent_body/__vmctl_fixture_after_source /__t083_parent_after_source }"
unset __t083_parent_body
__t083_config_sriov() {
    if [[ -e /sys/bus/pci/devices/0000:08:00.0 && ! -e /sys/bus/pci/devices/0000:09:00.0 ]]; then
        [[ ${1:-2} == 2 && ${2:-$NIC} == p0 && -n ${T083_HOST_OWNER:-} ]] || {
            fail "Unexpected T083 SR-IOV fixture request"
            return 1
        }
        echo "T083 fixture: configure 2 VFs on owning host $T083_HOST_OWNER p0"
        __on_remote_exec "$T083_HOST_OWNER" 'SRIOV_NUMVFS_NIC=/sys/class/net/p0/device/sriov_numvfs; SRIOV_NUMVFS_NIC2=/sys/class/net/p1/device/sriov_numvfs; __t083_upstream_config_sriov 2 p0; [[ ${TEST_FAILED:-0} == 0 ]]' || {
            fail "Owning host SR-IOV configuration failed"
            return 1
        }
    else
        __t083_upstream_config_sriov "$@"
    fi
}
__vmctl_fixture_after_source() {
    __t083_parent_after_source
    declare -F config_sriov >/dev/null || return 0
    local body
    body=$(declare -f config_sriov)
    [[ $body == *'__t083_config_sriov "$@"'* ]] && return 0
    eval "${body/config_sriov /__t083_upstream_config_sriov }"
    config_sriov() { __t083_config_sriov "$@"; }
}
