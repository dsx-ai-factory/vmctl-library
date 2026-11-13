#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/hairpin-owner.sh"
log=$(mktemp)
trap 'rm -f "$log"' EXIT
role=host
__vmctl_host_role() { [[ $role == host ]]; }
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
NIC=p0 NIC2=p1 VF=nonexistent-t072-vf VF2=nonexistent-t072-vf2
TEST_FAILED=1 move_rc=0
command() {
    if [[ $* == ip\ link\ show\ dev* ]]; then return 1; fi
    printf '%s\n' "$*" >> "$log"
    return "$move_rc"
}
err() { TEST_FAILED=1; }
on_remote_exec() { ( eval "$1" ); }
cleanup_mpesw() { upstream_called=1; }
__cleanup() { cleanup_ports="$VF $VF2"; }
__vmctl_install_hairpin_owner
__vmctl_install_hairpin_owner
upstream_called=0
cleanup_mpesw
[[ $upstream_called == 1 && $TEST_FAILED == 1 ]]
[[ $(cat "$log") == $'ip -n ns0 link set dev p0 netns 1\nip -n ns1 link set dev p1 netns 1' ]]
__cleanup
[[ $cleanup_ports == 'p0 p1' && $VF == nonexistent-t072-vf ]]
move_rc=9 upstream_called=0 TEST_FAILED=0
if cleanup_mpesw; then exit 1; fi
[[ $TEST_FAILED == 1 && $upstream_called == 0 ]]
TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh
__cleanup
[[ $cleanup_ports == 'nonexistent-t072-vf nonexistent-t072-vf2' ]]
role=dpu TESTNAME=test-ovs-dpdk-hairpin-multiport-esw-mode.sh
__cleanup
[[ $cleanup_ports == 'nonexistent-t072-vf nonexistent-t072-vf2' ]]
echo 'PASS: PF namespace return, inherited failure isolation, cleanup failure propagation, actual cleanup ports and test/role guards'
