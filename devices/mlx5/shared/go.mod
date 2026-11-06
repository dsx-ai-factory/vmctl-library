module github.com/nvidia-dev/vmctl/devices/mlx5/shared

go 1.26.10

require github.com/nvidia-dev/vmctl/devices/docaflow v0.0.0
replace github.com/nvidia-dev/vmctl/devices/docaflow => ../docaflow
require github.com/nvidia-dev/vmctl v0.0.0
replace github.com/nvidia-dev/vmctl => ../../../deps/vmctl
