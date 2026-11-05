module github.com/nvidia-dev/vmctl/devices

go 1.26.10

// Shared device libraries and their consumers must be staged and hashed together.
// Stage the mlx5 implementation and its shared flowactions dependency in one module.

require (
	github.com/nvidia-dev/vmctl v0.0.0
	golang.org/x/sys v0.47.0
)

// Use the Core revision pinned by the deps/vmctl submodule for checkout builds.
// Switch to a tagged vmctl dependency after the first Core release.
// Device package builds through vm use its embedded SDK.
replace github.com/nvidia-dev/vmctl => ../deps/vmctl
