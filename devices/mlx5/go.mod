module github.com/NVIDIA/vmctl/devices/mlx5

go 1.26.10

require (
	github.com/NVIDIA/vmctl v0.0.0
	github.com/NVIDIA/vmctl/devices/docaflow v0.0.0
	golang.org/x/sys v0.48.0
)

// Use the Core revision pinned by the deps/vmctl submodule for checkout builds.
// Switch to a tagged vmctl dependency after the first Core release.
// Device package builds through vm use its embedded SDK.
replace github.com/NVIDIA/vmctl => ../../deps/vmctl

replace github.com/NVIDIA/vmctl/devices/docaflow => ./docaflow

require github.com/NVIDIA/vmctl/devices/mlx5/shared v0.0.0

replace github.com/NVIDIA/vmctl/devices/mlx5/shared => ./shared
