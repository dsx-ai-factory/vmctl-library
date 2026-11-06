module github.com/nvidia-dev/vmctl/devices/connectx9

go 1.26.10

require (
	github.com/nvidia-dev/vmctl v0.0.0
	golang.org/x/sys v0.47.0
)

// Use the Core revision pinned by the deps/vmctl submodule for checkout builds.
// Switch to a tagged vmctl dependency after the first Core release.
// Device package builds through vm use its embedded SDK.
replace github.com/nvidia-dev/vmctl => ../../deps/vmctl

require github.com/nvidia-dev/vmctl/shared/mlx5 v0.0.0

replace github.com/nvidia-dev/vmctl/shared/mlx5 => ../../shared/mlx5

require github.com/nvidia-dev/vmctl/shared/firmware v0.0.0

replace github.com/nvidia-dev/vmctl/shared/firmware => ../../shared/firmware

require github.com/nvidia-dev/vmctl/devices/docaflow v0.0.0
replace github.com/nvidia-dev/vmctl/devices/docaflow => ../mlx5/docaflow
