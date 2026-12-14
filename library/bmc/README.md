<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Standalone BMC images

`library/bmc-amd64` and `library/bmc-arm64` contain the `vm-bmc-mock`
application (upstream `bmc-mock` with the [VM adapter](#vm-adapter)), Podman,
the `vm-bmc-virsh` power/media shim, and their startup service. A fresh VM with a declared power target starts Redfish without another
image layer, a registry, or internet access. Readiness checks the running service
and its Redfish endpoint.

The default simulator is a `generic_ami` host, instance 1, with no DPUs. Firmware
metadata defaults are explicitly `mock-*`. These defaults live in
`/etc/vm/bmc-defaults`; deployment values in `/etc/vm/environment` override them.
The application image ID is recorded in `/etc/vm/bmc-image-id`. Persistent account
state lives in `/var/lib/vm-bmc-mock`, independently of container replacement.

Declare `power_target` in the stack to authorize control of one target VM. This
runtime binding is required by the upstream libvirt backend: without it, startup
is rejected. No application download or derived image is needed. DPU deployments
set `BMC_MACHINE_ROLE=dpu`, their hardware profile,
DPU count/index, and instance/firmware metadata. NICo-derived BMCs retain their
SMBIOS and DHCP setup and inherit this application. Rebuild parents before
children; existing VM disks are not upgraded by rebuilding an image.

Runtime container downloads are disabled. An explicit `BMC_MOCK_IMAGE` override
must name a container already present in the image; otherwise startup fails with
a rebuild instruction. Custom child images can preload another application.

A minimal amd64 deployment uses the library image directly:

```yaml
version: '0.6'
name: standalone-bmc
vms:
  target:
    image: library/ubuntu-26.04-amd64:latest
  bmc:
    image: library/bmc-amd64:latest
    power_target: target
    depends_on: [target]
```

Select the corresponding ARM64 images and firmware when deploying on ARM64.
There is no NICo controller or application-image environment variable required.

## Build

Use the matching source-staging hook before the normal image build. It copies
only the shim sources, their local Go dependencies, pinned toolchain metadata,
the adapter crate, and the mock application's source pin into the
recipe's `inputs/`.
The host needs Python 3; compilation and container builds run inside the image
builder after the image cache check. Native builds avoid cross-build emulation.

```sh
./library/bmc/arm64/build-inputs.sh
vm image build -t library/bmc-arm64:latest \
  --arg qemu_accelerator=kvm --arg qemu_cpu_model=host \
  "$(realpath library/bmc/arm64/build)"

# On an amd64 build host:
./library/bmc/build-inputs.sh
vm image build -t library/bmc-amd64:latest "$(realpath library/bmc/build)"
```

For ARM64 emulation, replace the two native build arguments above with
`--arg qemu_accelerator=tcg --arg qemu_cpu_model=cortex-a72`. The default
`host` CPU requires native acceleration. Use the same emulation arguments
when building the ARM64 Ubuntu parent under TCG.

The image builder compiles the shim with the Go toolchain pinned by `go.mod`.
It then assembles the checksum-verified upstream workspace with the adapter as a
member ([`bmc-mock/assemble.sh`](bmc-mock/assemble.sh)) and builds it using
Podman with [`bmc-mock/Containerfile`](bmc-mock/Containerfile), which pins the
same Rust and runtime images by digest as upstream's bmc-mock Dockerfile. Builders use
4 CPUs, 16 GiB RAM, and an 80 GiB disk; runtime defaults remain 1 CPU and 1 GiB
RAM. Generated binaries and container archives are not host cache inputs.
Nothing is published to a registry by these commands. First boot starts the
service after loading deployment configuration; it does not download software.

## VM adapter

[`adapter/`](adapter/) is the `vm-bmc-mock` crate. It runs upstream
`bmc-mock` unchanged, as a library, on the library seams upstream added for
embedding applications: a router extension inside bmc-mock's Redfish
middleware, a virtual-media drive lock, an exclusive libvirt session, and a
restart-semantics flag. On top of them it adds what is specific to these VMs:

- **Restart semantics.** It tells the libvirt backend that a reset or reboot
  relaunches the target from its saved definition, as the vm daemon does, so
  restarts reapply the boot order and consume a Redfish one-time override.
- **Media identity.** An inserted read-only medium reports its opaque identity
  under `Oem.VM.MediaId` on its VirtualMedia resource, read from the shim's
  `domblklist --details` `vm-media://ID` source.
- **One-time media boot.** `VirtualMedia/{id}/Actions/Oem/VM.BootOnce` takes the
  `Image` and `MediaId` the drive reported, checks them under the drive's lock,
  and selects that exact medium through the shim's `boot-selection`,
  `boot-default` and `boot-once-media` commands before starting or resetting
  the target in the same libvirt session. It does not change ordinary Redfish
  boot policy: a pending Redfish one-time override stays pending for the next
  Redfish reset. A retry of an accepted boot does not reset again.
- **Launch options.** It accepts the libvirt-mode options of upstream
  `bmc-mock` that [`run-bmc-mock.sh`](run-bmc-mock.sh) passes, and also accepts
  the NVSwitch tray profiles as host-role BMCs.

The shim ([`shims/virsh`](shims/virsh)) owns the VM side of this contract: it
translates the backend's virsh commands for the vm daemon and keeps the media
selection. The adapter speaks the shim's protocol only through the backend's
libvirt session, and the shim needs no change for it.

The adapter is a member of the pinned infra-controller workspace, like
`library/nvswitch/nvos-sim`. To work on it outside an image build, run
[`bmc-mock/test.sh`](bmc-mock/test.sh), or assemble the workspace yourself:

```sh
work=$(mktemp -d)
workspace=$(sh library/bmc/bmc-mock/assemble.sh "$work")
cd "$workspace"
cargo test --package vm-bmc-mock
cargo clippy --package vm-bmc-mock --all-targets -- -D warnings
```

`assemble.sh` copies `adapter/` to the workspace's `crates/vm-bmc-mock`, so edit
the copy in this repository and assemble again, or link it into an extracted
workspace. Format with the workspace's `rustfmt.toml` (nightly `cargo fmt`).
When the adapter's dependencies change, regenerate
[`adapter/Cargo.lock.patch`](adapter/Cargo.lock.patch) as the diff between the
pinned archive's `Cargo.lock` and the workspace's.

## Factory reset and the BMC's network

A factory reset (`Manager.ResetToDefaults`) restores the BMC's accounts and
settings. bmc-mock's libvirt backend changes nothing else: the guest keeps its
addresses and DHCP leases, and sends no DHCP until a lease's ordinary renewal.
A real BMC restarts, so a client that withholds DHCP from a BMC it has just
reset and waits for the BMC to ask again would wait for that renewal.

Set `BMC_FACTORY_RESET_NETWORK=true` in the deployment's guest environment to
model the restart. `vm-bmc-reset-network.service`
([`reset-network.sh`](reset-network.sh)), which `vm-bmc-mock.service` brings up
with it, then watches the factory reset count that bmc-mock saves with its
account state. It reads the count and nothing else from that file. When the
count rises:

- every interface that holds a DHCPv4 lease stays up for
  `BMC_FACTORY_RESET_NETWORK_GRACE` seconds (default 3), so the reset's own
  HTTP exchange can finish;
- it is taken down, loses its leased addresses and stays down for
  `BMC_FACTORY_RESET_NETWORK_OUTAGE` seconds (default 5);
- it comes back up with a new `systemd-networkd` DHCP client. With no leased
  address and no lease left, its next DHCP message is a new request, not a
  renewal.

Static addresses are not touched, on an interface of their own or beside a
lease, and a BMC with no lease is left as it is.

The count to start from is recorded once, by a step `vm-bmc-mock.service` runs
before it starts the simulator, so no reset can be accepted before it. A BMC
with no saved state yet starts from 0. A BMC whose saved count is already above
0 when the setting is first turned on starts from that count: those resets came
before the service and are not replayed. After that the recorded count is the
last reset whose restart was attempted on every interface. A reset that was
saved while the service was not running, or whose restart was interrupted by a
stop, is handled when the service next starts; an interface that had already
been restarted may then be restarted a second time.

Each reset appends one line per interface to
`/var/lib/vm-bmc-reset-network/events.log`: the count, when it was seen, the
lease held before, when the interface went down and came up, and its leased
addresses right after the restart. An interface that could not be taken down,
brought up or given a new DHCP client is recorded as `action=failed` with the
step that failed. A failure to take an interface down (`reason=link-down`) is
final for that reset: the reset is still counted and the interface is not
retried, so it keeps its lease. From the moment an interface goes down until it
is up with a new DHCP client it is named in
`/var/lib/vm-bmc-reset-network/pending`. Stopping the service, starting it
again and every later read of the count try to bring a pending interface up;
success is recorded as `action=restore`, and an interface that still fails
stays pending and is recorded once per run as `action=failed-restore`. The
default is `false`, which leaves a factory reset exactly as before.

## Verification

```sh
python3 -m unittest discover -s library/bmc/tests/unit
./library/bmc/bmc-mock/test.sh
python3 library/bmc/tests/standalone/run.py --arch arm64
```

The live test checks startup rejection for an unbound BMC, then host/DPU BMCs
controlling separate declared targets. All five VMs have no network interfaces
or external egress;
Redfish is probed through guest-local HTTPS. It checks container identity and
actual isolated power transitions, then removes every fixture VM. Use `--image`
to test a newly built candidate without replacing the library tag. Existing
power/media shim and account-persistence suites remain applicable.


## Qualification on spark2 (2026-10-14)

The ARM64 image was built from the Ubuntu library parent and tagged locally as
`library/bmc-arm64:latest`:
`sha256:dc774747785c90081c5617628d66a65c8d37e961115f103ca569046f1d12b055`.
The baked application ID is
`18790a1c3db3c126ca465e1212ce4baf93c8220c07f51c753a3156c2dfc72839`.

The offline live test passed unbound-startup rejection, host and DPU Redfish,
and isolated ForceOff/On against actual target VM states. All five fixtures were
removed. Logs remain on spark2 at
`~/.local/state/codex-tmux/vm-bmc-standalone-native-20261014.log` and
`~/.local/state/codex-tmux/vm-bmc-standalone-live-20261014-v3.log`.

An initial live run exposed the launcher's invalid combination of zero DPUs and
DPU firmware flags. Firmware arguments are now conditional on a positive DPU
count, with regressions in both the launcher and the older power-test fixture.
Eight Python regressions, the Go power-fixture tests, NICo architecture and
self-hosted-control-plane checks, library planning, and workflow-contract checks
passed. The amd64 recipe uses the same provisioner and launcher, but an amd64 VM
build/live acceptance was not run in this qualification. NICo child images must
be rebuilt to consume the updated parent; existing deployments were not changed.

### Modeled BF4 firmware bridge

The BMC shim supports `firmware-state power-target`,
`firmware-stage power-target MANIFEST_PATH PAYLOAD_PATH`, and
`firmware-activate power-target SHA256`. Each returns the device SDK firmware
snapshot as JSON. Stage streams the opaque payload over the existing BMC vsock
media endpoint; guest paths are never sent to the daemon.

The daemon authenticates the BMC's peer CID through its existing power binding.
It selects exactly one filesystem-enabled `bf4` device attached to that bound
machine through a `dpu` or `dpu-b` port, with `firmware_psid` configured. Both
ports of the same logical board refer to one store. Other attached NICs,
including CX9s with the same PSID, are not board firmware authorities. Missing
or multiple eligible boards fail closed. No stack fields or device descriptor
fields are added.

The broker and device use `pkg/device/firmware.Store` and its cross-process
transaction lock. Staging checks the manifest, board PSID, payload length, and
package/component digests before acknowledging durable storage. Activation
selects the matching staged digest. Stored bytes are modeled firmware data;
the emulator does not execute vendor firmware. Inventory reads return persisted
state without rehashing every payload; staging, activation, and device attach
perform the applicable integrity checks.

`require-host-privilege power-target Restricted` verifies the bound BF4 board's
explicit `privilege_mode: zero-trust` configuration. It uses the same authenticated
BMC binding and rejects other modes, missing policy, and missing or ambiguous
board authority. It does not change device privilege or acknowledge an unenforced
mode. The BF4 device package enforces restricted host access independently.


### Native BMC managed media

The shim exposes `media-state power-target`, `media-import power-target PATH`,
and `media-insert`, `media-eject`, and `media-destroy power-target ID` for the
native BMC installer. State returns a JSON array; mutations return a JSON media
record. Import hashes and streams a nonempty regular file (up to 4 GiB) through
the existing authenticated media broker, and verifies the returned checksum and
size. Insert and eject verify the returned ID and insertion state. These commands
retain the daemon's BMC-to-machine binding; they do not accept arbitrary domains.
