module github.com/NVIDIA/vmctl/devices/mlx5/shared

go 1.26.10

require github.com/NVIDIA/vmctl/devices/docaflow v0.0.0
replace github.com/NVIDIA/vmctl/devices/docaflow => ../docaflow
require github.com/NVIDIA/vmctl v0.0.0
replace github.com/NVIDIA/vmctl => ../../../deps/vmctl
