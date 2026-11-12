#!/bin/bash
set -euo pipefail
python3 /home/vm/update-existing.py localhost/bf4-ovs-suite:gre-ipv6-fix1 t079-baseline-restore1
python3 /home/vm/run-control-case.py test-ovs-dpdk-illegal-offload-flow.sh t079-peer-baseline1
python3 /home/vm/run-control-case.py test-ovs-dpdk-ct-tcp-no-ethdev.sh t028-peer-regression1
python3 /home/vm/probe-final-fixture.py t079-final-baseline-health1
python3 /home/vm/probe-sweep-identities.py > /home/vm/case-evidence/t079-peer-baseline1/final-identities.json
