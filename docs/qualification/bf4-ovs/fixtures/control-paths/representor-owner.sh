# SPDX-License-Identifier: MIT
# Identify external host-VF representors on the owning DPU, using devlink's
# controller/PF/VF tuple rather than host netdev phys_switch_id discovery.
__vmctl_get_rep() {
    local vf=$1 nic=${2:-$NIC} pf
    if __vmctl_host_role && [[ $nic == p0 || $nic == p1 ]]; then
        [[ $vf =~ ^[0-9]+$ ]] || return 2
        pf=${nic#p}
        local code quoted
        code='import json,subprocess,sys; ports=json.loads(subprocess.check_output(["devlink","-j","port","show"]))["port"]; matches=[p["netdev"] for p in ports.values() if p.get("flavour")=="pcivf" and p.get("controller")==1 and p.get("pfnum")==int(sys.argv[1]) and p.get("vfnum")==int(sys.argv[2]) and p.get("netdev")]; assert len(matches)==1, matches; print(matches[0])'
        printf -v quoted '%q ' python3 -c "$code" "$pf" "$vf"
        on_bf "$quoted"
    else
        __vmctl_upstream_get_rep "$@"
    fi
}
__vmctl_install_representor_owner() {
    declare -F get_rep >/dev/null || return 0
    local body
    body=$(declare -f get_rep)
    [[ $body == *'__vmctl_get_rep "$@"'* ]] && return 0
    eval "${body/get_rep /__vmctl_upstream_get_rep }"
    get_rep() { __vmctl_get_rep "$@"; }
}
__vmctl_fixture_after_source() {
    __vmctl_install_namespace_owner
    __vmctl_install_traffic_owner
    __vmctl_restore_control_roles
    __vmctl_install_representor_owner
}
