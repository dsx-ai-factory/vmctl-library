#!/bin/bash
set -euo pipefail
mkdir /home/vm/src/t081-status
 tar -xf /home/vm/t081-status-source.tar -C /home/vm/src/t081-status
cd /home/vm/src/t081-status/bf4
go test -race -count=1 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws github.com/nvidia-dev/vmctl/devices/mlx5/shared/ethernet
go test -count=1 -tags connectx9 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model
go vet github.com/nvidia-dev/vmctl/devices/mlx5/shared/model
/home/vm/src/vmctl/build/bin/vm --state-dir /home/vm/suite-state devices build /home/vm/src/t081-status/bf4/cmd/bf4 --tag localhost/bf4-ovs-suite:t081-status
