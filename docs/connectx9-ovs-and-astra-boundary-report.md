# CX9 stock OVS qualification and ASTRA release boundary

## Completed on spark4

Stock Ubuntu Open vSwitch 3.3.9 with TC hardware offload passes on the managed
CX9 ECPF/host topology. Hosts use unmodified Ubuntu 24.04 ARM64, Linux
6.8.0-147-generic, rdma-core and perftest. No device-model changes were needed
after the ingress-metadata and function-MAC fixes.

Run `CX9_FORWARD_MODE=ovs bash devices/connectx9/tests/switchdev/run.sh
/absolute/evidence/path` on one shell line. The fixture installs OVS, enables
hardware offload, connects the external host representor and physical uplink,
and checks:

- 384 WRITEs at 256, 4097 and 65536 bytes in both directions, with all six
  destination-buffer comparisons passing.
- Removing the host representor from OVS yields 0/3 pings; restoring it gives
  5/5. Controller driver unbind/rebind, switchdev reconfiguration and OVS port
  recreation recover 5/5 pings and another 384 WRITEs / six comparisons.
- Both IPv4 datapath flows report `offloaded:yes, dp:tc`, each with 4,731
  packets and 4,764,730 bytes after rebind. TC rules are `in_hw` on both ports.
  All OVS interfaces have empty error fields.
- Networkd restart preserves host addresses. Captured dmesg has no kernel
  WARNING/BUG or failed HCA teardown/enable. Fixture and cleanup exit zero.

The final fixture assertions were strengthened to require at least 4 MiB and
64 packets on an offloaded IPv4 flow in each direction, exact `in_hw` lines,
and empty OVS interface errors. Those exact assertions pass against this run's
saved output; shell syntax checks pass.

Native package:
`d123ba9a6079a6ca40f7d1acab5d8b7664946c5be6ab52a460f4083e8ef88c04`.
Evidence: `/home/awrenn/tmp/cx9-ovsfixture/evidence/`, mirrored from
`/home/dt-admin/cx9-ovsfixture/evidence/` on spark4. The temporary stack is gone;
the baseline `astra-*` and `cx9-ecpf-*` VMs remain running.

Together with the [metadata qualification](connectx9-ingress-metadata-report.md),
this package passes 3,072 WRITEs across software TC, hardware TC, Linux bridge
and OVS, plus 384 in the original ECPF lifecycle fixture. All 54 destination
comparisons pass. These are registered host-RAM surrogate buffers, not physical
GPU memory. No RC recovery algorithm changed; no new TLA+ claim is made.

## Papercuts and limits

- OVS qualification is the stock Ubuntu kernel/TC datapath. DOCA OVS, Weave,
  Xplane, DPA, BF4 firmware and multi-plane operation are not qualified by it.
- Default Linux bridge VLAN attachment still warns about unsupported packet
  reformat INSERT/REMOVE_HEADER. Untagged bridge offload and TC VLAN actions
  pass; VLAN-aware bridge support remains a separate TODO.
- Remote-vport statistics and several optional initialization probes remain
  unsupported and produce driver log messages.
- Live fixtures download packages each run; dependency pinning/caching remains
  necessary for reproducibility. Controller-first switchdev boot is required
  by the tested startup sequence.
- Real RTX Pro attachment, GPU memory registration and DMA reachability remain
  open, as recorded in [the TODO](spectrum-x-todo.md).

## Physical deployment artifacts, not an emulation blocker

The current infra-controller checkout pins Xplane `3.5.0020` and the Weave
nightly `v26.8.0-d464e7bf-nightly`. Anonymous registry rechecks on 2026-11-03
return HTTP 401 for these staging images; public Xplane `3.5.0041` and Weave
`v26.8.0` remain accessible. The new evidence is
`/home/awrenn/tmp/astra-profile-recheck/image-probes.json`. No credentials or
hardware-backed secrets were accessed.

NICo requires an exact `RA2.2-runtime.yaml` ConfigMap for BF4 ASTRA and explicit
BF4 OS ISO / PSID-to-PLDM firmware inputs. The checked-in examples contain
placeholder URLs; test fixtures contain a dummy runtime configuration.
The downloaded `RA2.2-runtime-only.yaml` reference includes CX9 settings but
has a different name/version contract and is not a validated substitute.
See [NICo's deployment contract](https://docs.nvidia.com/infra-controller/documentation/getting-started/installation-options/dpf-setup).

DPF 26.8 describes BF4 support as Beta with OS/firmware available to selected
partners and customers. Its ASTRA services target BF4 with CX9. The public
DOCA 3.5 Xplane setup guide targets CX8; its PF setup cannot establish the
correct BF4/CX9 presentation by itself.
Sources: [DPF release requirements](https://networking-docs.nvidia.com/dpf/26.8.0/doca-platform-framework-v26-8-0),
[Xplane service guide](https://networking-docs.nvidia.com/doca/archive/3-5-0/doca-xplane-service-guide).

For physical BF4 provisioning, obtain a matched BF4/CX9 release bundle or its
accessible artifact locations, including the intended Xplane/Weave versions,
exact runtime profile, BF4 OS ISO and PSID-specific firmware. These artifacts are not prerequisites for the mock device: it implements the
firmware-facing PCI/MMIO/DMA/command interfaces consumed by stock drivers.
Continue against available stock Xplane/Weave binaries, implementing and testing
the interfaces they require. Exact NICo maintenance-API and physical hardware
compatibility still require separate validation. The earlier classification
of this artifact gap as a model-development blocker was incorrect.

Changes and reports are local and uncommitted. No Git operations, public writes
or artifact publication were performed.
