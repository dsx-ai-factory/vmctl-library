#!/bin/bash
set -uo pipefail
python3 /home/vm/run-control-case.py test-ovs-dpdk-multiport-esw-inverse.sh t100-post-t079-baseline1
case_status=$?
python3 /home/vm/probe-final-fixture.py t100-post-t079-health1
health_status=$?
if (( case_status != 0 )); then exit "$case_status"; fi
exit "$health_status"
