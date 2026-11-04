module github.com/nvidia-dev/vmctl/devices/nvidia_gpu/tool

go 1.26.10

require (
	github.com/nvidia-dev/vmctl/devices/nvidia_gpu v0.0.0
	gopkg.in/yaml.v3 v3.0.1
)

// The tool shares the device's identity model. The device module requires
// Core through the deps/vmctl submodule.
replace (
	github.com/nvidia-dev/vmctl => ../../../deps/vmctl
	github.com/nvidia-dev/vmctl/devices/nvidia_gpu => ..
)
