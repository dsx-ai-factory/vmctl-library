# SPDX-License-Identifier: MIT
# Retained BF4 lab adapter; upstream test files and assertions are unchanged.
# Software ports belong to the DPU running OVS; hardware VFs remain on the host.
declare -gA __vmctl_dpu_ns=()
__vmctl_host_role() { [[ -e /sys/bus/pci/devices/0000:09:00.0 && -n ${BF_IP:-} ]]; }
__vmctl_software_port() { [[ $1 == int0 || $1 == br-phy ]]; }
__vmctl_remote_command() {
    local quoted
    printf -v quoted '%q ' "$@"
    on_bf "$quoted"
}
__vmctl_config_ns() {
    local ns=$1 dev=$2
    if declare -F __vmctl_prepare_host_pf >/dev/null; then
        __vmctl_prepare_host_pf "$dev" || { err "Host PF peer setup failed"; return 1; }
    fi
    if __vmctl_host_role && __vmctl_software_port "$dev"; then
        __vmctl_remote_command ip link show dev "$dev" || return
        __vmctl_dpu_ns[$ns]=1
        local quoted
        printf -v quoted '%q ' config_ns "$@"
        on_bf_exec "$quoted; [[ \${TEST_FAILED:-0} == 0 ]]" || { err "DPU validation failed"; return 1; }
    else
        __vmctl_upstream_config_ns "$@"
    fi
}
ip() {
    if __vmctl_host_role; then
        local ns=''
        if [[ ${1:-} == netns && ${2:-} == exec ]]; then ns=${3:-}; fi
        if [[ ${1:-} == -netns || ${1:-} == -n ]]; then ns=${2:-}; fi
        if [[ ${1:-} == netns && ${2:-} == del ]]; then ns=${3:-}; fi
        if [[ -n $ns && ${__vmctl_dpu_ns[$ns]:-0} == 1 ]]; then
            __vmctl_remote_command command ip "$@"
            return
        fi
    fi
    command ip "$@"
}
__vmctl_install_namespace_owner() {
    declare -F config_ns >/dev/null || return 0
    local body
    body=$(declare -f config_ns)
    [[ $body == *'__vmctl_config_ns "$@"'* ]] && return 0
    eval "${body/config_ns /__vmctl_upstream_config_ns }"
    config_ns() { __vmctl_config_ns "$@"; }
}
__vmctl_generate_traffic() {
    if __vmctl_host_role && [[ ${__vmctl_dpu_ns[ns0]:-0} == 1 && ${__vmctl_dpu_ns[ns1]:-0} == 1 ]]; then
        local quoted
        printf -v quoted '%q ' __vmctl_upstream_generate_traffic "$@"
        on_bf_exec "$quoted; [[ \${TEST_FAILED:-0} == 0 ]]" || { err "DPU validation failed"; return 1; }
    else
        __vmctl_upstream_generate_traffic "$@"
    fi
}
__vmctl_install_traffic_owner() {
    declare -F generate_traffic >/dev/null || return 0
    local body
    body=$(declare -f generate_traffic)
    [[ $body == *'__vmctl_generate_traffic "$@"'* ]] && return 0
    eval "${body/generate_traffic /__vmctl_upstream_generate_traffic }"
    generate_traffic() { __vmctl_generate_traffic "$@"; }
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
}
# Bash RETURN fires after a sourced helper returns, after its definitions exist.
# It is not inherited by ordinary functions; original assertion bodies are intact.
trap '__vmctl_fixture_after_source' RETURN
