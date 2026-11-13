module github.com/nvidia-dev/vmctl/qualification/t100

go 1.26.10

require (
	github.com/nvidia-dev/vmctl v0.0.0
	golang.org/x/sys v0.47.0
)

// Use the Core revision pinned by the deps/vmctl submodule for checkout builds.
// Switch to a tagged vmctl dependency after the first Core release.
// Device package builds through vm use its embedded SDK.
replace github.com/nvidia-dev/vmctl => /home/awrenn/Projects/vmctl-weave-core

require github.com/nvidia-dev/vmctl/devices/mlx5/shared v0.0.0

replace github.com/nvidia-dev/vmctl/devices/mlx5/shared => /home/awrenn/Projects/vmctl-library-weave-devices/devices/mlx5/shared



require github.com/nvidia-dev/vmctl/devices/docaflow v0.0.0
replace github.com/nvidia-dev/vmctl/devices/docaflow => /home/awrenn/Projects/vmctl-library-weave-devices/devices/mlx5/docaflow

require github.com/nvidia-dev/vmctl/devices/bf4 v0.0.0
replace github.com/nvidia-dev/vmctl/devices/bf4 => /home/awrenn/Projects/vmctl-library-weave-devices/devices/bf4
