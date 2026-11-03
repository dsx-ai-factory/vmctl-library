# NIC-backed stock Weave/Xplane bring-up, 2026-11-02

## Result

On spark4, stock Weave v26.8.0 controls a modeled BF3 host PF through stock
DOCA OVS 3.5.0052-1 and Ubuntu 24.04 ARM64 drivers. The host obtained
10.26.0.1/31 from Weave DHCP; gateway 10.26.0.0 replied to 5/5 pings. Deleting
`astra-host` through `vpcctl` stopped forwarding (0/3 replies). Recreating the
attachment restored forwarding (5/5). The repeatable test passed again; see
[script and captured output](fixtures/astra-nic-lab/).

This demonstrates control-plane-driven local BF3 forwarding. It is not a
cross-host VXLAN test, GPU RDMA test, hardware-offload qualification, DPA
execution test, or BF4 management of a remote SuperNIC. No model, driver,
provider, service binary, or shared SDK code changed in this experiment.

Xplane 3.5.0041 does not start on the available topology. Its stock binary
requires exactly two or four uplinks per group, contiguous plane IDs and common
physical switch identity. Our CX9 exposes one ordinary PF and its
`phys_switch_id` read returns EOPNOTSUPP. A BF3 diagnostic supplies real switch
identity but only one uplink in this VM; it also fails topology validation.
Neither fake sysfs identity nor duplicated logical ports were used to bypass it.

## Deployed topology and software

The [stack snapshot](fixtures/astra-nic-lab/vm.yaml) creates:

- `astra-control`: BF3 DPU attachment and a separate CX9 host PF, 4 CPUs/8 GiB.
- `astra-host`: the paired BF3 host PF, 2 CPUs/2 GiB.
- `astra-peer`: a separate CX9, directly networked with the controller CX9,
  plus a virtio peer on the BF3 wire, 2 CPUs/2 GiB.

The controller's local CX9 PF is diagnostic access, not remote VHCA ownership.
All run native ARM64 KVM with explicit AAVMF firmware. The earlier
`astra-services` inspection VM remains available. Previously stopped NICo VMs
and their disks remain preserved. Local BMC work was not changed.

Native device build digests:

- BF3: `sha256:71169e9990819542e8b952a084c0ef99d5bc08bd152e32e08b6166c57df84387`
- CX9: `sha256:3f1b8ac052933063914919b1207de4ed8fc3c4024eacdbbd1758eae78c0cec36`

Images remain pinned to the ARM64 manifests in
[software inventory](astra-software-deliverables.md). Kernel is
6.8.0-147-generic; DOCA packages came from the signed public 3.5.0 ARM64-DPU
repository. No registry credentials or hardware-backed secrets were accessed.

## Configuration required for the successful BF3 check

1. Install `linux-modules-extra-$(uname -r)` and load `mlx5_ib` **before**
   entering switchdev. With the opposite order, this run produced no BF3 RDMA
   device even though the representor auxiliary driver was bound. Cycling
   legacy → switchdev after loading the module restored it. Root cause and
   reboot coverage remain open.
2. Set BF3 `flow_steering_mode=dmfs` and eswitch mode `switchdev`.
3. Reserve 256 2-MiB hugepages, mount hugetlbfs and configure OVS:
   `doca-init=true`, `hw-offload=true`, `dpdk-max-memzones=50000`,
   **`hw-offload-ct-size=0`, `flow-limit=128`**. Restart OVS explicitly.
   The last two are existing small-model settings from
   `library/dpu/build/native-ovs.sh`. They disable CT offload reservations and
   bound flow scale; this is not full-size production DOCA qualification.
4. Use netdev bridges and DPDK physical/representor ports. Final BF3 uplink is
   `ens18np0` (0000:01:00.0) on `br-xplane`; patch `xp-down` connects it to
   `cx-up` on `br-underlay0`, whose address is 10.250.0.1/31. This path is only
   diagnostic wiring: Xplane is stopped and has not programmed its forwarding.
   CX9 `ens19np0` is no longer in that bridge.
5. Weave underlay configuration selects BF3 PCI 0000:01:00.0,
   `underlayInterface: br-underlay0`, `overlayDHCPInterface: nic0`,
   `dhcpBridgeName: br-dhcp0`, `dropBridgeName: br-drop0`, `nicIDType: mac`,
   and `overlayNetworkPrefixLength: 12`. Add actual internal port `nic0` to
   `br-dhcp0`, bring it up and run DHCP with `--managed-interfaces nic0`.
   Restart DHCP after OVS/interface recreation and let flow-controller reconcile.
6. Stock `vpcctl create-vnet --id astra-test --subnet-v4 10.16.0.0/12 --vni 100`
   and `create-attachment --id astra-host --vnet-id astra-test --type pf
   --rep ens18nc1pf0` create the host attachment. Stock networkd on the host
   obtains its DHCP lease; `networkctl reconfigure ens18np0` triggers retry.

The final uplink and host representor both have positive OVS ofports and empty
error fields. Port numbers can change after attachment recreation; do not
hardcode them. Weave's generated bridges and flows are controller-owned.

## Papercuts and missing contracts

- `PHASE_READY` was returned while the representor had an OVS port error.
  Acceptance must include port errors, DHCP, and actual forwarding changes.
- Default DOCA reservations failed with `invalid actions memory size, exceeds
  512 (core 524288, ct 502080) chunks of 64 bytes`. Small stock reservations
  resolved this without inflating model capabilities.
- Base Ubuntu image lacks mlx5_ib until modules-extra is installed. Ordering
  relative to switchdev matters in the observed setup; reproduce independently.
- Xplane logs collapse topology errors into `Failed to read topology from
  OVSDB`; inspecting stock binary diagnostics exposed the 2/4-uplink rule.
- CX9 needs an actual multiport/plane and management identity contract, not
  simply BF3's PCI ID or a fabricated switch-ID file. Ownership and steering
  must correspond to real modeled resources.
- Weave's generated bridge names exceed Linux's 15-character netdev limit.
  OVS emits warnings; the tested patch/representor path still works. Do not
  assume the corresponding internal Linux interface exists.
- OVS restart can leave service/interface state requiring reconciliation;
  startup ordering is not yet packaged into an unattended fixture.
- OVS adjusted 2048 requested queue descriptors to the modeled 1024 and ignored
  representor MTU 9216 when its manager was at 1500. Jumbo traffic is untested.
- Stock libibverbs emitted a missing `/etc/libibverbs.d` warning in tcpdump.
  This did not prevent the DHCP/ICMP test; provider packaging needs checking
  before attributing future RDMA failures to the device model.

## Next implementation boundary

Implement real CX9 multiport discovery and management ownership, then drive
stock Xplane with two genuine modeled plane uplinks. Verify topology reporting,
a maintenance/control operation, and its packet-forwarding effect. Reuse shared
mlx5 mechanisms while retaining distinct BF3 and CX9 devices. Keep unsupported
capabilities disabled. Full BF4/ASTRA qualification still requires the matching
OS/profile/firmware deliverables documented in the software inventory.

Any out-of-order recovery changes require TLA+ validation. No recovery behavior
changed here. Real RTX Pro GPU registration and NIC DMA selection remain open;
this control-plane test does not resolve the mock-to-real GPU question.

## Evidence

Remote: `/home/dt-admin/astra-nic-lab/weave-control-test.txt` and controller
`/var/tmp/astra-nic-evidence/`. Local copies:
`/home/awrenn/tmp/astra-nic-lab/evidence/`. The repeatable check and its output
are also stored under `docs/fixtures/astra-nic-lab/`. Runtime token files were
not copied. Work is local and uncommitted; no Git commands or public writes
were performed in this turn.

The next ownership milestone is recorded in
[connectx9-ecpf-report.md](connectx9-ecpf-report.md): the separate CX9 fixture
now exposes a management ECPF controlling a host PF and passes stock RDMA
transfers. Multi-plane steering and Xplane support remain outstanding.
