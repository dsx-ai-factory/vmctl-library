module github.com/NVIDIA/vmctl/devices/nvidia_gpu/tool

go 1.26.10

require (
	github.com/NVIDIA/vmctl/devices/nvidia_gpu v0.0.0
	gopkg.in/yaml.v3 v3.0.1
)

// The tool shares the device's identity model. The device module requires
// Core through the deps/vmctl submodule.
replace (
	github.com/NVIDIA/vmctl => ../../../deps/vmctl
	github.com/NVIDIA/vmctl/devices/nvidia_gpu => ..
)
