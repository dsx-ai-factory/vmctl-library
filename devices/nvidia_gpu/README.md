<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Simulated NVIDIA GB200 GPU

A native device that presents the four GPUs of one GB200 compute tray as PCI
functions, plus a guest stub driver that binds them as `nvidia`. Together they
satisfy GPU inventory that looks for NVIDIA GPUs through udev, such as NICo's
Scout, which runs `nvidia-smi` only when a PCI device has sysattrs
`vendor=0x10de` and `driver=nvidia`.

The device has no compute, memory or NVLink data path, and the stub driver
creates no `/dev/nvidia*` nodes. `nvidia-smi` output comes from elsewhere,
such as a mock NVML library.

## Device

Each port, `gpu0` to `gpu3`, is one function with the identity of a GB200:
vendor `0x10de`, device `0x2941`, class `0x0302` (3D controller), revision
`0xa1`. It has a 16 MiB BAR0, like a real GB200, and no interrupts. BAR0 starts
with a read-only register block; everything else reads zero and ignores
writes:

| Offset | Register | Value |
| --- | --- | --- |
| `0x00` | magic | `0x3147564e` (`NVG1`) |
| `0x04` | ABI | `1` |
| `0x08` | GPU index | `0` to `3`, from the port |

Bind each port once, normally all four to one compute-tray VM:

```yaml
devices:
  tray:
    build: ./devices/nvidia_gpu
vms:
  compute:
    devices:
      gpu0: {source: tray, port: gpu0}
      gpu1: {source: tray, port: gpu1}
      gpu2: {source: tray, port: gpu2}
      gpu3: {source: tray, port: gpu3}
```

Each binding uses one native PCI slot.

## Guest driver

`guest/kmod` is an out-of-tree kernel module named `nvidia`. It matches
`10de:2941`, checks the register block's magic and ABI, and refuses any other
device. It exposes the GPU index as `gpu_index` in the device's sysfs
directory. Build it against the guest kernel with `make -C guest/kmod`, or
install it through DKMS with `guest/kmod/dkms.conf`. It cannot coexist with
NVIDIA's real driver, whose module has the same name.

The in-tree `nouveau` driver also probes these functions. It reads the magic
as an unknown chipset and leaves them unbound, so the stub driver can bind them
once loaded. Guests that load the stub at boot should blacklist `nouveau`, as
NVIDIA's driver packages do.

## Tests

```sh
go -C devices/nvidia_gpu test -race ./...
```

`tests/udev/test.sh` needs `library/ubuntu-26.04-arm64:latest` and an ARM64
KVM host. It boots one VM with a tray, builds the driver and a libudev program
that repeats Scout's GPU match, and checks the match finds no GPUs before the
driver loads and four after. The guest installs build packages, so it needs
package-mirror access. The script removes its stack, including after failure.

```sh
bash devices/nvidia_gpu/tests/udev/test.sh
```
