#!/bin/bash
set -euo pipefail
cd /home/vm/src/t090-fix1/bf4
go test -race -count=1 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model github.com/nvidia-dev/vmctl/devices/mlx5/shared/qos github.com/nvidia-dev/vmctl/devices/mlx5/shared/functionpeer
go test -count=1 -tags connectx9 github.com/nvidia-dev/vmctl/devices/mlx5/shared/model
go vet github.com/nvidia-dev/vmctl/devices/mlx5/shared/model
/home/vm/src/vmctl/build/bin/vm --state-dir /home/vm/suite-state devices build /home/vm/src/t090-fix1/bf4/cmd/bf4 --tag localhost/bf4-ovs-suite:t090-fix1
