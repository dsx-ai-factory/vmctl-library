<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Simulated NVIDIA GB200 GPU

A native device presents four GB200 PCI functions and a guest stub driver.
Each GPU exchanges fabric state with a simulated NVLink switch tray through
its managed network uplink. The driver exposes identity, fabric state and
health in sysfs. An operator can fail one GPU and clear the fault while the VM
runs, with `nvidia-gpu-tray fault` ([FAULT.md](FAULT.md)). The device has no compute or GPU memory and
creates no GPU character devices.

## Device

Each port, `gpu0` to `gpu3`, is one function with the identity of a GB200:
vendor `0x10de`, device `0x2941`, class `0x0302` (3D controller), revision
`0xa1`. It has a 16 MiB BAR0, like a real GB200, and no interrupts. It
declares one managed network uplink, its NVLink, and uses the MAC
`02:` followed by the low 40 bits of its fabric GUID there. The tray declares
device storage, which holds only its fault markers.

The device's parameters place the tray in its rack, as the NVLink switch's compute-node inventory reports it:

| Parameter | Default | Meaning |
| --- | --- | --- |
| `chassis_serial` | `NVSIMCHASSIS0` | Rack chassis serial, 1 to 13 printable characters without spaces. The device accepts at most 13 characters. |
| `slot_number` | `1` | Rack slot of the tray. |
| `tray_index` | `0` | Index among the rack's compute trays. |
| `host_id` | `1` | The tray's OS domain. |

From these, each GPU gets a module ID, its port's index plus one, and a UUID
derived from the tray's place and the GPU's index. Its fabric GUID is the
FNV-64a hash of the UUID: which the switch inventory lists as the GPU's `uid`.

BAR0 starts with a read-only register block; everything else reads zero and
ignores writes. Integers are little-endian 32-bit words; strings are ASCII,
NUL-padded to their field. The identity block is fixed; the fabric block
changes as the switch tells the GPU its state; the health block changes as a
fault is injected or cleared:

| Offset | Register | Value |
| --- | --- | --- |
| `0x00` | magic | `0x3147564e` (`NVG1`) |
| `0x04` | ABI | `3` |
| `0x08` | GPU index | `0` to `3`, from the port |
| `0x0c` | module ID | `1` to `4` |
| `0x10` | slot number | parameter |
| `0x14` | tray index | parameter |
| `0x18` | host ID | parameter |
| `0x1c` | features | bit 0: the health block is present |
| `0x20` | UUID | 48 bytes, `GPU-…` |
| `0x50` | chassis serial | 16 bytes |
| `0x60` | fabric state | NVML's numbering: `1` not started, `2` in progress, `3` completed |
| `0x64` | clique ID | the GPU's partition |
| `0x68` | fabric generation | counts fabric changes; read it before and after the fabric registers |
| `0x70` | cluster UUID | 16 bytes, the NVLink domain, network order |
| `0x80` | health | `0` ok, `1` failed |
| `0x84` | health generation | counts health changes |

The health block is an addition within ABI 3. The features word was a
reserved word that reads zero on a device without the block, so a guest reads
the health block only when bit 0 of the features word is set. Later additions
take further bits; the ABI changes only when an existing register does.

Until the switch answers, or without a bound uplink, a GPU is not started.
A GPU is ok unless a fault has been set for it.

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
`fabric_generation`. On a device with the health block it exposes `health`,
`ok` or `failed`, also read live. It polls the fabric and health generations every 500 ms and
emits a `change` uevent for each change. Build it against the guest kernel with
`make -C guest/kmod`, or install it through DKMS with `guest/kmod/dkms.conf`.
It cannot coexist with NVIDIA's real driver, whose module has the same name.

The in-tree `nouveau` driver also probes these functions. It reads the magic
as an unknown chipset and leaves them unbound, so the stub driver can bind them
once loaded. Guests that load the stub at boot should blacklist `nouveau`, as
NVIDIA's driver packages do.

`guest/install.sh DEVICE` builds and installs the stub driver for every
installed guest kernel. It installs no vendor userspace utilities.

## Tray inventory

`nvidia-gpu-tray inventory` prints a compute-node entry for the NVLink switch.
Use `--chassis-serial`, `--slot-number`, `--tray-index`, and `--host-id` to
select the tray, and `--link-macs` for its four switch-facing links.

## Fault injection

`nvidia-gpu-tray fault set STACK/DEVICE GPU` fails one GPU of a tray while
its VM runs, `fault clear STACK/DEVICE GPU` clears the fault, and
`fault list STACK/DEVICE` prints the failed GPU indexes. `STACK/DEVICE` is the
tray as `vm device inspect` names it and `GPU` its index, `0` to `3`. See
[FAULT.md](FAULT.md) for the options, lifetime and what the commands do
underneath.

## Tests

Run `go test ./...` in this device directory and in `tool/` for device-model,
identity, fault-marker, fault-command and switch-inventory coverage. The explicit
`tests/udev/test.sh` workflow checks PCI binding in a disposable guest, then
fails one GPU and clears the fault from the host: each change must bring a
`change` uevent for that GPU's PCI device and the matching `health`, and the
other GPUs must stay `ok` without a uevent. `tests/udev/selftest.sh` checks
that case's uevent matching and guest half against stand-ins, without a guest.

## Execution checkpoints

Capture and source resume retain the current fabric observations. Destination
restore validates the saved fabric GUID and explicit `reset-to-blank` policy,
then resets volatile fabric observations and restarts discovery. Identity and
wiring come from the pinned device configuration. This is a fabric-emulator
policy, not GPU workload or VRAM migration. The hello worker is joined during
freeze and restarted on resume, and so is the fault watcher. Health is not
checkpoint state: it follows the fault markers in device storage.
