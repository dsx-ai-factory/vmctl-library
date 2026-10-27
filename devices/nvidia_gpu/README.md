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
creates no `/dev/nvidia*` nodes. `nvidia-smi` is NVIDIA's own, unmodified,
running on Mokka's mock NVML library (`guest/mokka`).

## Device

Each port, `gpu0` to `gpu3`, is one function with the identity of a GB200:
vendor `0x10de`, device `0x2941`, class `0x0302` (3D controller), revision
`0xa1`. It has a 16 MiB BAR0, like a real GB200, and no interrupts.

The device's parameters place the tray in its rack, as NVML platform info and
the NVLink switch's compute node inventory report it:

| Parameter | Default | Meaning |
| --- | --- | --- |
| `chassis_serial` | `NVSIMCHASSIS0` | Rack chassis serial, 1 to 13 printable characters without spaces. nvidia-smi on Blackwell reports at most 13, the length of a real rack serial. |
| `slot_number` | `1` | Rack slot of the tray. |
| `tray_index` | `0` | Index among the rack's compute trays. |
| `host_id` | `1` | The tray's OS domain. |

From these, each GPU gets a module ID, its port's index plus one, and a UUID
derived from the tray's place and the GPU's index. Its fabric GUID is the
FNV-64a hash of the UUID: the PDI the guest's mock NVML reports, which the
switch's inventory lists as the GPU's `uid`.

BAR0 starts with a read-only register block; everything else reads zero and
ignores writes. Integers are little-endian 32-bit words; strings are ASCII,
NUL-padded to their field:

| Offset | Register | Value |
| --- | --- | --- |
| `0x00` | magic | `0x3147564e` (`NVG1`) |
| `0x04` | ABI | `2` |
| `0x08` | GPU index | `0` to `3`, from the port |
| `0x0c` | module ID | `1` to `4` |
| `0x10` | slot number | parameter |
| `0x14` | tray index | parameter |
| `0x18` | host ID | parameter |
| `0x20` | UUID | 48 bytes, `GPU-…` |
| `0x50` | chassis serial | 16 bytes |

Bind each port once, normally all four to one compute-tray VM:

```yaml
devices:
  tray:
    build: ./devices/nvidia_gpu
    parameters:
      chassis_serial: "1822725100200"
      slot_number: "21"
      tray_index: "11"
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
device. It exposes the GPU's identity in its sysfs directory:
`gpu_index`, `module_id`, `uuid`, `chassis_serial`, `slot_number`,
`tray_index` and `host_id`. Build it against the guest kernel with
`make -C guest/kmod`, or install it through DKMS with `guest/kmod/dkms.conf`.
It cannot coexist with NVIDIA's real driver, whose module has the same name.

The in-tree `nouveau` driver also probes these functions. It reads the magic
as an unknown chipset and leaves them unbound, so the stub driver can bind them
once loaded. Guests that load the stub at boot should blacklist `nouveau`, as
NVIDIA's driver packages do.

## Tray tool

`tool` is the `nvidia-gpu-tray` command, a separate Go module that shares the
device's identity model. Build it with `go build -buildvcs=false` in `tool`.

- `nvidia-gpu-tray profile --base BASE --output OUTPUT`, in a guest, writes
  the mock NVML profile for the GPUs the stub driver bound. It starts from
  `BASE`, such as Mokka's GB200 profile, and sets the tray's platform info
  and each GPU's UUID, PCI address, minor number and module ID. GPUs are
  ordered by PCI address, as NVML enumerates them. It fails when no GPU is
  bound, rather than let the mock fall back to its default eight GPUs.
- `nvidia-gpu-tray inventory --chassis-serial S --slot-number N
  --tray-index N --host-id N [--link-mac MAC]` prints the tray's compute node
  entry for the simulated NVLink switch's inventory (`NVSWITCH_INVENTORY`),
  from the same parameters as the device.

## Profile generation

`guest/systemd/vmctl-nvidia-gpu-profile` writes the mock NVML profile,
`/run/nvml-mock/config.yaml`, with `nvidia-gpu-tray profile`, starting from
Mokka's GB200 profile. Images link `/etc/nvml-mock/config.yaml`, where the
mock NVML looks, to it. Two things run the script:

- `guest/udev/70-vmctl-nvidia-gpu.rules`, as each simulated GPU binds to the
  stub driver. The driver can bind late. NICo's Scout, for example, binds it
  when its pre-start script re-triggers PCI events. Running inside udev's
  event handling means the profile exists by the time a later
  `udevadm settle` returns, before anything runs `nvidia-smi`. udev's
  sandbox may forbid writes under `/etc`, which is why the profile is in
  `/run`.
- `guest/systemd/vmctl-nvidia-gpu-profile.service`, once at boot, before
  `forge-scout` and `nvidia-persistenced`.

Without simulated GPUs the driver never loads and the script does nothing.
Install the script in `/usr/local/libexec`, the tool in `/usr/local/bin` and
the rule in a udev rules directory. NICo's lab Scout image installs all three
(`library/nico/lab-arm64`).

## Guest NVML stack

`guest/mokka/build.sh OUTPUT` builds, for the machine's architecture:

- `usr/bin/nvidia-smi` from NVIDIA's `nvidia-utils-580` package, unmodified;
- `usr/lib/<multiarch>/libnvidia-ml.so.1`, Mokka's mock NVML
  ([NVIDIA/k8s-test-infra](https://github.com/NVIDIA/k8s-test-infra)) at a
  pinned revision with the patches in `guest/mokka`;
- `usr/share/nvml-mock/profiles/gb200.yaml`, Mokka's GB200 tray profile.

`sources.env` pins every download by SHA-256. The build needs Go, gcc, make,
curl, patch and `dpkg-deb`. The mock reads its profile from
`/etc/nvml-mock/config.yaml` unless `MOCK_NVML_CONFIG` names another, so
programs that run `nvidia-smi` need no environment.

### Patches

`0001-mocknvml-report-the-PDI-as-the-GPU-fabric-GUID.patch`: `nvidia-smi`
reports the GPU fabric GUID (`platform.gpu_fabric_guid`) from the first eight
bytes of NVML platform info's `ibGuid`, little-endian. Mokka left that field
zero. The patch fills it with the GPU's PDI, which is what Grace-Blackwell
reports and what Mokka already derives as the FNV-64a hash of the GPU's UUID.
NVLink fabric managers identify GPUs by this GUID, so the switch's GPU
inventory uses the same values. The patch includes a Mokka unit test. Drop it
once Mokka carries the change.

## Tests

```sh
go -C devices/nvidia_gpu test -race ./...
go -C devices/nvidia_gpu/tool test -race ./...
```

`tests/udev/test.sh` needs `library/ubuntu-26.04-arm64:latest` and an ARM64
KVM host. It boots one VM with a tray, builds the driver and a libudev program
that repeats Scout's GPU match, and checks the match finds no GPUs before the
driver loads and four after. The guest installs build packages, so it needs
package-mirror access. The script removes its stack, including after failure.

```sh
bash devices/nvidia_gpu/tests/udev/test.sh
```

`tests/nvidia-smi/test.sh` uses the same VM, loads the driver, builds the
guest NVML stack and the tray tool, generates the profile and runs Scout's
exact `nvidia-smi` query. It checks that every row parses as Scout parses it,
that each GPU's fabric GUID is the FNV-64a hash of its UUID, and that every
GPU's place, module ID and fabric GUID match the switch inventory the tool
prints for the same parameters.

```sh
bash devices/nvidia_gpu/tests/nvidia-smi/test.sh
```
