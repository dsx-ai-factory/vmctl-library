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

Each GPU also has its own NVLink to the simulated NVLink switch tray
(`library/nvswitch`), as a managed network uplink. Over it the switch tells
the GPU its fabric state, NVLink domain and clique (partition), as the fabric
manager does on real hardware ([FABRIC.md](FABRIC.md)). The guest's
`nvidia-smi` reports them.

The device has no compute or memory, the link carries no GPU data, and the
stub driver creates no `/dev/nvidia*` nodes. `nvidia-smi` is NVIDIA's own,
unmodified, running on Mokka's mock NVML library (`guest/mokka`).

## Device

Each port, `gpu0` to `gpu3`, is one function with the identity of a GB200:
vendor `0x10de`, device `0x2941`, class `0x0302` (3D controller), revision
`0xa1`. It has a 16 MiB BAR0, like a real GB200, and no interrupts. It
declares one managed network uplink, its NVLink, and uses the MAC
`02:` followed by the low 40 bits of its fabric GUID there.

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
NUL-padded to their field. The identity block is fixed; the fabric block
changes as the switch tells the GPU its state:

| Offset | Register | Value |
| --- | --- | --- |
| `0x00` | magic | `0x3147564e` (`NVG1`) |
| `0x04` | ABI | `3` |
| `0x08` | GPU index | `0` to `3`, from the port |
| `0x0c` | module ID | `1` to `4` |
| `0x10` | slot number | parameter |
| `0x14` | tray index | parameter |
| `0x18` | host ID | parameter |
| `0x20` | UUID | 48 bytes, `GPU-…` |
| `0x50` | chassis serial | 16 bytes |
| `0x60` | fabric state | NVML's numbering: `1` not started, `2` in progress, `3` completed |
| `0x64` | clique ID | the GPU's partition |
| `0x68` | fabric generation | counts fabric changes; read it before and after the fabric registers |
| `0x70` | cluster UUID | 16 bytes, the NVLink domain, network order |

Until the switch answers, or without a bound uplink, a GPU is not started.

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
      gpu0: {source: tray, port: gpu0, network: nvlink-g1}
      gpu1: {source: tray, port: gpu1, network: nvlink-g2}
      gpu2: {source: tray, port: gpu2, network: nvlink-g3}
      gpu3: {source: tray, port: gpu3, network: nvlink-g4}
```

Each binding uses one native PCI slot. Each `network` is one GPU's NVLink, a
network shared only with the switch tray's NIC for that GPU; the switch's
inventory names that NIC as the GPU's `link_mac`. Omit `network` for GPUs
whose NVLinks are not simulated.

## Guest driver

`guest/kmod` is an out-of-tree kernel module named `nvidia`. It matches
`10de:2941`, checks the register block's magic and ABI, and refuses any other
device. It exposes the GPU's identity in its sysfs directory:
`gpu_index`, `module_id`, `uuid`, `chassis_serial`, `slot_number`,
`tray_index` and `host_id`. It also exposes the fabric state, read live:
`fabric_state`, `fabric_clique_id`, `fabric_cluster_uuid` and
`fabric_generation`. It polls the generation every 500 ms and emits a `change`
uevent for each change. Build it against the guest kernel with
`make -C guest/kmod`, or install it through DKMS with `guest/kmod/dkms.conf`.
It cannot coexist with NVIDIA's real driver, whose module has the same name.

The in-tree `nouveau` driver also probes these functions. It reads the magic
as an unknown chipset and leaves them unbound, so the stub driver can bind them
once loaded. Guests that load the stub at boot should blacklist `nouveau`, as
NVIDIA's driver packages do.

`guest/install.sh DEVICE` installs the whole guest side into a running Ubuntu
system, as an OS image carries it: the driver built for every installed kernel
(in `updates/`), the guest NVML stack, the tray tool, and the profile hook's
udev rule and boot unit. `/etc/nvml-mock` links to the profile and fabric
overrides the hook writes under `/run`. It needs package-mirror and network
access for build packages and the pinned sources, and removes the build
packages it added and its build caches afterwards, so images keep their size.

## Tray tool

`tool` is the `nvidia-gpu-tray` command, a separate Go module that shares the
device's identity model. Build it with `go build -buildvcs=false` in `tool`.

- `nvidia-gpu-tray profile --base BASE --output OUTPUT`, in a guest, writes
  the mock NVML profile for the GPUs the stub driver bound. It starts from
  `BASE`, such as Mokka's GB200 profile, and sets the tray's platform info
  and each GPU's UUID, PCI address, minor number and module ID. GPUs are
  ordered by PCI address, as NVML enumerates them. It fails when no GPU is
  bound, rather than let the mock fall back to its default eight GPUs.
- `nvidia-gpu-tray overrides --output OUTPUT`, in a guest, writes the mock
  NVML's runtime overrides: each bound GPU's fabric state, clique ID and
  cluster UUID, by NVML device index. The mock re-reads them about once a
  second.
- `nvidia-gpu-tray inventory --chassis-serial S --slot-number N
  --tray-index N --host-id N [--link-macs MAC,MAC,MAC,MAC]` prints the tray's
  compute node entry for the simulated NVLink switch's inventory
  (`NVSWITCH_INVENTORY`), from the same parameters as the device. The link
  MACs are the switch NICs for each GPU's NVLink, in module order.

## Profile generation

`guest/systemd/vmctl-nvidia-gpu-profile` writes the mock NVML profile,
`/run/nvml-mock/config.yaml`, with `nvidia-gpu-tray profile`, starting from
Mokka's GB200 profile. It also writes the fabric overrides,
`/run/nvml-mock/overrides.yaml`, with `nvidia-gpu-tray overrides`. Images link
`/etc/nvml-mock/config.yaml` and `/etc/nvml-mock/overrides.yaml`, where the
mock NVML looks, to them. Two things run the script:

- `guest/udev/70-vmctl-nvidia-gpu.rules`, as each simulated GPU binds to the
  stub driver, and whenever a GPU's fabric state changes. The driver can bind late. NICo's Scout, for example, binds it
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

`tests/fabric/test.sh` runs the tray with the simulated NVLink switch tray,
each GPU on its own NVLink network. It installs the guest stack with
`guest/install.sh`, then repartitions through the switch's NMX-C. It checks
that each GPU's `nvidia-smi -q` fabric section follows:

- every GPU completed in the default partition 32766;
- two GPUs moved to a new partition get its clique, and the other two are not
  started;
- moved GPUs get their new partition's clique;
- deleting a partition leaves its GPUs not started.

It needs `library/nvswitch-arm64:latest` built from this checkout.

```sh
bash devices/nvidia_gpu/tests/fabric/test.sh
```
