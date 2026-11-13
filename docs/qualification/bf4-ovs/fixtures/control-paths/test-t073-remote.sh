#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail
. "$(dirname "$0")/hairpin-owner.sh"
__vmctl_host_role() { [[ $role == host ]]; }
role=host TESTNAME=test-ovs-dpdk-hairpin-pf-2-pf-basic.sh TEST_FAILED=0
on_remote_exec() { ( eval "$*" ); }
config_remote() { :; }
verify_ping() { TEST_FAILED=1; return 0; }
generate_traffic() { :; }
__vmctl_install_hairpin_owner
__vmctl_install_hairpin_owner
if on_remote_exec 'config_remote; verify_ping; generate_traffic'; then exit 1; fi
[[ $TEST_FAILED == 1 ]]
TEST_FAILED=0
verify_ping() { :; }
generate_traffic() { TEST_FAILED=1; return 0; }
if on_remote_exec 'config_remote; verify_ping; generate_traffic'; then exit 1; fi
[[ $TEST_FAILED == 1 ]]
TEST_FAILED=0
generate_traffic() { return 7; }
if on_remote_exec 'config_remote; verify_ping; generate_traffic'; then exit 1; fi
[[ $TEST_FAILED == 1 ]]
TEST_FAILED=0
generate_traffic() { :; }
on_remote_exec 'config_remote; verify_ping; generate_traffic'
[[ $TEST_FAILED == 0 ]]
TEST_FAILED=1
on_remote_exec 'config_remote; verify_ping; generate_traffic' && exit 1
[[ $TEST_FAILED == 1 ]]
TEST_FAILED=0
verify_ping() { TEST_FAILED=1; }
TESTNAME=other-test.sh
on_remote_exec 'config_remote; verify_ping; generate_traffic'
[[ $TEST_FAILED == 0 ]]
TESTNAME=test-ovs-dpdk-hairpin-pf-2-pf-basic.sh role=dpu
on_remote_exec 'config_remote; verify_ping; generate_traffic'
[[ $TEST_FAILED == 0 ]]
echo 'PASS: T073 remote ping/traffic failures and command status reach initiator; success, inherited failure and role/test guards preserved'
