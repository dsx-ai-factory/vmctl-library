#!/bin/bash
set -euo pipefail
mkdir -p /home/vm/gre-retire-fix1-build
tar -xf /home/vm/gre-retire-fix1-source.tar -C /home/vm/src
cd /home/vm/src/bf4
sed -i 's|=> ../../../Projects/vmctl-weave-core|=> /home/vm/src/vmctl|' go.mod
go test github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws -run GRE -count=1 2>&1 | tee /home/vm/gre-retire-fix1-build/focused.log
go test -race github.com/nvidia-dev/vmctl/devices/mlx5/shared/ethernet github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws github.com/nvidia-dev/vmctl/devices/mlx5/shared/model github.com/nvidia-dev/vmctl/devices/docaflow 2>&1 | tee /home/vm/gre-retire-fix1-build/race.log
go test -tags connectx9 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model 2>&1 | tee /home/vm/gre-retire-fix1-build/cx9.log
/home/vm/src/vmctl/build/bin/vm --state-dir /home/vm/suite-state devices build /home/vm/src/bf4/cmd/bf4 --tag localhost/bf4-ovs-suite:gre-retire-fix1 2>&1 | tee /home/vm/gre-retire-fix1-build/build.log
python3 /home/vm/update-existing.py localhost/bf4-ovs-suite:gre-retire-fix1 gre-retire-fix1
python3 /home/vm/run-gre-flow-capture.py test-ovs-dpdk-ct-gre.sh gre-retire-fix1

python3 /home/vm/run-case.py test-ovs-dpdk-ct-gre-2.sh gre-two-after-retire-fix1
python3 /home/vm/run-case.py test-ovs-dpdk-ct-gre-dec-ttl.sh gre-ttl-after-retire-fix1

python3 /home/vm/run-case.py test-ovs-dpdk-vlan-vxlan.sh tagged-vxlan-after-gre-fixes
python3 /home/vm/run-case.py test-ovs-dpdk-ct-geneve.sh geneve-after-gre-fixes
