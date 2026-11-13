#!/bin/bash
set -euo pipefail
mkdir /home/vm/t079-diag-build
tar -xf /home/vm/t079-diag-source.tar -C /home/vm/src
cd /home/vm/src/bf4-t079-diag
go test github.com/nvidia-dev/vmctl/devices/mlx5/shared/model -run 'TestManagedFDB|TestManagedSwitch' -count=1 2>&1 | tee /home/vm/t079-diag-build/focused.log
/home/vm/src/vmctl/build/bin/vm --state-dir /home/vm/suite-state devices build /home/vm/src/bf4-t079-diag/cmd/bf4 --tag localhost/bf4-ovs-suite:t079-arp-diag1 2>&1 | tee /home/vm/t079-diag-build/build.log
python3 /home/vm/update-existing.py localhost/bf4-ovs-suite:t079-arp-diag1 t079-arp-diag1
python3 /home/vm/run-t079-wire.py test-ovs-dpdk-illegal-offload-flow.sh t079-arp-diag1
