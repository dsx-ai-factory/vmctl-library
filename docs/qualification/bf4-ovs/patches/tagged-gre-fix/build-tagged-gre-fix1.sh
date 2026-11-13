#!/bin/bash
set -euo pipefail
mkdir -p /home/vm/tagged-gre-fix1-build
tar -xf /home/vm/tagged-gre-fix1-source.tar -C /home/vm/src
cd /home/vm/src/bf4
sed -i 's|=> ../../../Projects/vmctl-weave-core|=> /home/vm/src/vmctl|' go.mod
go test github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws -run "Geneve|GRE" -count=1 2>&1 | tee /home/vm/tagged-gre-fix1-build/focused.log
go test -race github.com/nvidia-dev/vmctl/devices/mlx5/shared/ethernet github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws github.com/nvidia-dev/vmctl/devices/mlx5/shared/model github.com/nvidia-dev/vmctl/devices/docaflow 2>&1 | tee /home/vm/tagged-gre-fix1-build/race.log
go test -tags connectx9 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model 2>&1 | tee /home/vm/tagged-gre-fix1-build/cx9.log
/home/vm/src/vmctl/build/bin/vm --state-dir /home/vm/suite-state devices build /home/vm/src/bf4/cmd/bf4 --tag localhost/bf4-ovs-suite:tagged-gre-fix1 2>&1 | tee /home/vm/tagged-gre-fix1-build/build.log
python3 /home/vm/update-existing.py localhost/bf4-ovs-suite:tagged-gre-fix1 tagged-gre-fix1
python3 /home/vm/run-case.py test-ovs-dpdk-vlan-gre.sh tagged-gre-fix1
python3 /home/vm/run-case.py test-ovs-dpdk-ct-gre.sh keyed-gre-after-tagged-fix1
python3 /home/vm/run-case.py test-ovs-dpdk-geneve-tlv.sh geneve-tlv-plain-first
python3 /home/vm/run-case.py test-ovs-dpdk-geneve-tlv-2.sh geneve-tlv-plain-two-first
