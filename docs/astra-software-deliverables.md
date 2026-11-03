# ASTRA software deliverable discovery

Inspected 2026-11-02. No Git operations, credentials, publication, cluster
changes or VM boots were needed for this discovery. Artifact availability and
Helm rendering are verified; service startup and BF4/CX9 compatibility are not.

## Concrete artifacts

NICo's local source defaults and anonymously accessible public releases differ.
Do not treat these releases as a tested interchangeable set.

| Component | NICo default | Public candidate verified |
| --- | --- | --- |
| Weave flow controller and DHCP agent | `nvcr.io/nvstaging/doca/weave-system:v26.8.0-d464e7bf-nightly`; `dpf-weave` chart of the same version | `nvcr.io/nvidia/doca/weave-system:v26.8.0`; `dpf-weave` chart `v26.8.0` |
| Xplane | `nvcr.io/nvstaging/doca/xplane:3.5.0020`; `xplane` chart `3.5.0020` | `nvcr.io/nvidia/doca/xplane:3.5.0041`; `xplane` chart `3.5.0041` |
| Spectrum-X runtime profile | External `ra2.2-runtime` ConfigMap, key `RA2.2-runtime.yaml` | Upstream BF4 test embeds a different `RA2.2-runtime-only.yaml`; reference candidate, not a verified replacement |
| BF4 OS/firmware | Site-provided OS ISO and PSID-specific PLDM bundles | Upstream BlueFieldSoftware example has `REPLACE_ME` URLs, including NIC firmware |

The two public charts were downloaded from
`https://helm.ngc.nvidia.com/nvidia/doca/charts/`. Anonymous OCI manifest and
config fetches succeeded for both public images. Both contain Linux AMD64 and
ARM64 variants. Image layers were not downloaded or executed.

Pinned public multi-platform image index digests:

- Weave: `sha256:a508d59ce75ebb35224356a6f6a7b0ab9f279924651e5e2d88d5375ee9c62384`.
- Xplane: `sha256:9355a6806b8cf4f616672a36033227eff56d35bb06f38637f33411fa24c3608e`.

ARM64 manifests:

- Weave: `sha256:1fbe5511ad0d722f37ecc3ef87f987da0921775329e7ed7e48e0d30ac5d383a5`.
- Xplane: `sha256:b7c51feae64b3a2d8c25dd3c49e9474da07062da614794914eeb7a6cb05aa781`.

Evidence, charts, image manifests/configs, rendered Kubernetes manifests,
reference profile, upstream source snapshots and SHA-256 inventory are retained
at `/home/awrenn/tmp/astra-deliverables/`.

## What the software actually controls

Upstream describes ASTRA as Advanced Secure Trusted Resource Architecture.
Weave and Xplane are concrete services used with that architecture, rather than
a single binary called ASTRA.

The downloaded Weave chart deploys one component per release; both are disabled
by default. Enabling each separately renders a DaemonSet successfully.
`/weave-flow-controller` uses host OVS sockets, OVS tools/libraries, persistent
state and a local gRPC socket. `/weave-dhcp-agent` supplies tenant DHCP and needs
network attachments and networking capabilities. Upstream documents `vpcctl`
as the NetworkIsolation client. Underlay bridges must already exist.

Xplane's image entrypoint is `/usr/bin/xplane`. The chart runs it privileged
with host networking and mounts `/dev/infiniband`, `/var/run/openvswitch` and
its configuration. NICo's maintenance client uses
`/var/run/xplane/core.sock` and Get/SetLinkMaintenance with a DPU PF netdev name.
The public chart does not mount `/var/run/xplane`; the documented CX8 service
uses a loopback gRPC endpoint. This release/interface alignment needs checking
before expecting NICo's client to connect to the public container.

The public Xplane service guide describes an OVS-DOCA/OpenFlow control path,
multiple PFs, switchdev, eswitch multiport and VF setup. Its explicit hardware
target is CX8; it is evidence for mechanisms, not proof of BF4/CX9 compatibility.
Do not infer a DPA programming ABI from the service names.

The upstream BF4 reference runtime profile is 230 lines and declares
`docaCCVersion: 3.4.0`, software CC, DSCP trust/PFC, adaptive-routing settings,
DMS configuration paths and ROCE_ACCL register fields. It includes CX9 device
ID 1025 entries. This provides concrete requirements to investigate, but the
profile name and software versions differ from NICo's default contract.

## Papercuts and deployment decision

- Staging Helm index and exact staging image probes returned HTTP 401
  anonymously. No secrets were accessed. Public releases are available without
  those credentials; exact nightly access remains unverified.
- Public Xplane chart `3.5.0041` defaults to `nvcr.io/nvstaging/doca/xplane`.
  Rendering with `--set image.repository=nvcr.io/nvidia/doca/xplane` succeeds
  and targets the verified public image.
- Default Weave rendering enables neither component. Separate explicit
  `weaveFlowController.enabled=true` and `weaveDHCPAgent.enabled=true` renders
  succeed; chart configuration still needs real topology and attachments.
- The catalog's Xplane documentation link returned 404. The archived DOCA 3.5
  service guide is accessible at the link below.
- The existing `Projects/vmctl/examples/dpf` lab is pinned to DPF v26.4.0 and
  requires native ARM64/KVM. This host is x86-64. It also uses repository DPU
  OS/legacy mlx5, not the new BF4/ConnectX-9 models. Starting that unchanged
  stack would not validate this integration.
- Upstream deployment examples have placeholders and older chart versions;
  they are structural examples, not a ready-to-boot matched artifact set.
- Exact `RA2.2-runtime.yaml`, matching BF4 OS/firmware URLs, public-service
  compatibility with NICo's maintenance ABI, and the intended DPF version
  remain unresolved. Do not rename the reference profile or advertise missing
  capabilities merely to get initialization to pass.

Next: inspect/run the public services in an isolated software lab to trace OVS
and driver operations, while resolving the BF4 software bundle and profile.
Then select a compatible DPF deployment and implement the actual device
requirements. A successful pod scheduling event alone is not acceptance;
stock service control must change forwarding and preserve verified RDMA data.

## Sources

- Local NICo defaults: `../infra-controller/crates/api-core/src/dpf_services.rs`
  (relative to the library repository's parent); runtime injection and BF4
  configuration: `crates/dpf/src/flavor.rs`, `sdk.rs`; maintenance client:
  `crates/agent/src/xplane_client.rs` in that repo.
- [Public Weave chart](https://catalog.ngc.nvidia.com/orgs/nvidia/doca/helm-charts/dpf-weave/v26.8.0).
- [Public Xplane chart](https://catalog.ngc.nvidia.com/orgs/nvidia/doca/helm-charts/xplane/-).
- [Upstream Weave guide](https://github.com/NVIDIA/doca-platform/blob/public-main/docs/public/advanced-configuration/dpuservices/doca-weave/README.md).
- [BF4 runtime reference](https://github.com/NVIDIA/doca-platform/blob/public-main/test/objects/xplane-weave/dpuflavortemplate.yaml).
- [BF4 software template](https://github.com/NVIDIA/doca-platform/blob/public-main/test/objects/infrastructure/bluefieldsoftware-bf4.yaml).
- [DOCA 3.5 Xplane guide](https://networking-docs.nvidia.com/doca/archive/3-5-0/doca-xplane-service-guide).

Upstream branch URLs are moving references; locally saved snapshots and hashes
record what was actually inspected.

## Subsequent ARM64 deployment

The user supplied spark4 as the ARM64 target. See [live service inspection](astra-spark4-bringup.md)
for pulled images, successful DHCP API access, vendor OVS requirements and
the remaining flow/Xplane topology blockers. The earlier no-boot/no-layer-pull
statements above describe discovery only.
