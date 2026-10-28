<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# NVLink switch tray images

`library/nvswitch-amd64` and `library/nvswitch-arm64` are the NVOS side of an
NVLink switch tray: the management surfaces that NICo and the Rack Management
Service (RMS) drive on a real tray. They run `nvos-sim`, which serves:

- **NVUE REST API** on port 443: revisions, actions, cluster applications,
  chassis location, accounts, and certificate import and binding, in the
  shapes the Rack Management Service (RMS) reads. Basic auth always; client
  certificates once an mTLS binding is applied.
- **NMX-C** (the NMX controller) gRPC on port 9370, open while the cluster
  and the controller's manager are enabled, plaintext, TLS or mTLS as the
  manager's encryption selects. Partition and inventory RPCs come from NICo's
  own NMX-C mock, built from the pinned infra-controller source; `nvos-sim`
  adds static configuration (`fm_config`), persistence and the control-plane
  state (`CONTROL_PLANE_STATE_CONFIGURED` once a topology is set).
- **SSH** for the `admin` user: OpenSSH with SFTP, the `nv` commands RMS
  runs, and NVOS's forced password change for an expired password.
- **The NVLink data path**: one link per GPU and one bridge per partition, so
  only GPUs in the same partition reach each other. Each GPU also learns its
  fabric state, domain and clique over its link.

On the switch, `nv` drives NVOS and `nmxc list|create|delete` manages
partitions through the local NMX-C. `nmxc` uses NMX-C's operator socket,
`/run/nvos-sim/nmxc.sock` (root only), which stays plaintext when RMS secures
the network port; `NMXC_ENDPOINT` (`unix:<path>` or an `http://` URL) overrides
it.

The tray's BMC is a separate VM, as on real hardware: the BMC serves Redfish
and the switch OS serves NVUE and NMX-C. Use `library/bmc-*` with an NVSwitch
tray profile and the NVOS VM as its power target:

```yaml
vms:
  nvswitch:
    image: library/nvswitch-arm64:latest
  nvswitch-bmc:
    image: library/bmc-arm64:latest
    power_target: nvswitch
    depends_on: [nvswitch]
    env:
      BMC_HARDWARE_PROFILE: {value: nvidia_switch_nd5200_ld}
      BMC_MACHINE_ROLE: {value: host}
      BMC_DPU_COUNT: {value: "0"}
```

The BMC presents the `MGX_NVSwitch_0` chassis (an `MT…` serial) and the
`P3809` board that NICo's site explorer classifies as an NVLink switch tray,
and its `System_0` reset power-cycles the NVOS VM, which starts NVOS again on
every boot.

## Configuration

Identity defaults live in `/etc/vm/nvswitch-defaults`. Deployment values in
`/etc/vm/environment` override them, so a stack sets them through `env:`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `NVSWITCH_CHASSIS_SERIAL` | `NVSIMCHASSIS0` | Rack chassis serial (`chassis-sn`), 1 to 13 printable ASCII characters (what GB200 GPUs report). Trays of one rack share it. |
| `NVSWITCH_SERIAL` | `NVSIM-SWITCH-0` | The tray's own serial number. |
| `NVSWITCH_SLOT_NUMBER` | `19` | Rack slot of the tray. |
| `NVSWITCH_TRAY_INDEX` | `0` | Index among the rack's switch trays. RMS elects the lowest index as fabric manager primary. |
| `NVSWITCH_TOPOLOGY_ID` | `0` | Rack topology identifier. |
| `NVSWITCH_ASICS` | `2` | NVSwitch ASICs on the tray. |
| `NVSWITCH_DOMAIN_UUID` | derived | NVLink domain UUID. Derived from the chassis serial, so every tray of a rack agrees on it. |
| `NVSWITCH_INVENTORY` | none | JSON file listing the compute trays and GPUs of the domain. |
| `NVSWITCH_INVENTORY_JSON` | none | The same inventory inline, as stack `env:` carries it. |
| `NVOS_ADMIN_PASSWORD` | `admin` | Password of a factory-fresh tray's `admin`. |
| `NVOS_ADMIN_PASSWORD_EXPIRED` | `false` | Require the first SSH login to change it, as on real NVOS. |
| `NVOS_MGMT_MAC` | none | Management NIC. When set, NVOS owns network configuration and NVLink port NICs stay unmanaged. |
| `NVOS_MGMT_ADDRESS` | DHCP | Static management address in CIDR form. |
| `NVOS_MGMT_GATEWAY` | none | Default gateway for a static address. |

The inventory lists each compute tray's location and GPUs. A GPU's `uid` is
its fabric GUID, as the compute host's `nvidia-smi` reports
`platform.gpu_fabric_guid`; NICo joins partitions to machines by it.

```json
{
  "compute_nodes": [
    {
      "chassis_serial": "RACK-1",
      "slot_number": 3,
      "tray_index": 0,
      "host_id": 1,
      "gpus": [
        { "uid": "0x0a00000000000101", "module_id": 1, "link_mac": "02:72:00:00:01:01" },
        { "uid": "0x0a00000000000102", "module_id": 2, "link_mac": "02:72:00:00:02:01" }
      ]
    }
  ]
}
```

`link_mac` on a GPU names the switch NIC cabled to it, on the GPU's own
point-to-point network, as each GB200 GPU has its own NVLinks. The switch
renames the NIC `nvl<tray_index>g<module_id>` and bridges the links of each
partition's GPUs. Omit `link_mac` for a GPU whose NVLink traffic is not
simulated.

Over each GPU link the switch also tells the GPU its fabric state: the NVLink
domain UUID as cluster UUID, and its partition's ID as clique ID. It sends this
whenever partitions change, in answer to the GPU's hello, and every 10
seconds. The protocol is in
[`devices/nvidia_gpu/FABRIC.md`](../../devices/nvidia_gpu/FABRIC.md); the
simulated GB200 GPU device speaks it, and its guest `nvidia-smi` reports the
result.

A tray with no inventory serves an NVLink domain without GPUs. That is enough
for NICo to enroll the switch and stamp the domain UUID on it.

Durable state lives in `/var/lib/nvos-sim/state.json`. Remove it to return the
tray to factory state, with every GPU in the default partition 32766.

## Build

Stage the sources, then build with the normal image builder. The host needs
only Python 3. The image build downloads the checksum-verified infra-controller
archive pinned in `source.env`, adds the `nvos-sim` crate as a workspace member
with its `Cargo.lock` entry, and compiles it in the toolchain container that the
pinned upstream uses. Podman is removed from the image afterwards; the tray
runs the binary directly.

```sh
./library/nvswitch/arm64/build-inputs.sh
vm image build -t library/nvswitch-arm64:latest \
  --arg nvswitch_cpu_model=host \
  "$(realpath library/nvswitch/arm64/build)"

# On an amd64 build host:
./library/nvswitch/build-inputs.sh
vm image build -t library/nvswitch-amd64:latest "$(realpath library/nvswitch/build)"
```

## Develop

`nvos-sim` is a member of the pinned infra-controller workspace. To work on it
outside an image build, extract the pinned archive, copy or link
`nvos-sim/` to its `crates/nvos-sim`, apply `nvos-sim/Cargo.lock.patch`, and
run Cargo there with `protoc` on `PATH`:

```sh
cargo test --package nvos-sim
cargo clippy --package nvos-sim --all-targets
```

When `nvos-sim`'s dependencies change, regenerate `Cargo.lock.patch` as the
diff between the pinned archive's `Cargo.lock` and the workspace's.

## Verification

Unit tests: `python3 -m unittest discover -s library/nvswitch/tests/unit`,
and `cargo test --package nvos-sim` in the development workspace.

Stack tests use the library test helpers from the pinned vmctl dependency:

- `tests/boots`, `arm64/tests/boots`: image layers, services, NVUE, `nv`.
- `arm64/tests/datapath`: two compute trays, each GPU on its own link; the default partition connects
  every GPU, separate partitions isolate them, and a deleted partition
  disconnects its GPUs.
- `arm64/tests/tray`: the NVOS VM with its BMC; the BMC's switch identity,
  power state, and a Redfish reset that power-cycles the NVOS VM back to a
  serving NVOS.
- `arm64/tests/rms-conformance`: the real RMS in lab mode (no switch client
  mTLS) drives the tray through placement lookup, certificate configuration,
  scale-up fabric manager configuration, fabric status and NVOS password
  rotation.
- `arm64/tests/rms-secure`: the real RMS in secure mode installs and binds a
  lab PKI's certificates for NVUE and NMX-C, after which the tray refuses
  clients without a certificate; placement, fabric configuration, status and
  password rotation then run over mutual TLS, and disabling mTLS returns the
  tray to server-only TLS.

Both RMS tests use the harness in `arm64/tests/rms-harness`, which builds the
pinned RMS and its test client with `stack up --build` and generates the lab
PKI for secure mode at first boot.

## Status

| Surface | State |
| --- | --- |
| NMX-C partitions, inventory, static configuration | Served, persistent |
| NVUE revisions, actions, cluster apps, accounts | Served; RMS lab mode verified end to end |
| Certificate import and NVUE/NMX-C mTLS binding | Served; RMS secure mode verified end to end |
| NVOS SSH, SFTP, `nv`, forced password change | Served; RMS lab mode verified |
| NVLink data path enforcing partitions | Served, stack-tested |
| GPU fabric state over each GPU link | Served, unit-tested; joint test with the GPU device pending |
| Switch tray BMC (Redfish identity, power control) | Served with `library/bmc`, stack-tested |
| NVOS factory reset, NVUE power cycle, NVOS image install | Not yet |
| amd64 data path and RMS tests | Not yet (arm64 only) |
