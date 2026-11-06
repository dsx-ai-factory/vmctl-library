module github.com/nvidia-dev/vmctl/shared/mlx5

go 1.26.10

require github.com/nvidia-dev/vmctl/devices/docaflow v0.0.0
replace github.com/nvidia-dev/vmctl/devices/docaflow => ../../devices/mlx5/docaflow
require github.com/nvidia-dev/vmctl v0.0.0
replace github.com/nvidia-dev/vmctl => ../../deps/vmctl
