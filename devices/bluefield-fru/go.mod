module github.com/NVIDIA/vmctl/devices/bluefield-fru

go 1.26.10

require github.com/NVIDIA/vmctl v0.0.0

// Checkout builds use the Core revision pinned by deps/vmctl.
// Device builds through vm use its embedded SDK.
replace github.com/NVIDIA/vmctl => ../../deps/vmctl
