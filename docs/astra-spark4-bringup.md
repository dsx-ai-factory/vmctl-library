# ASTRA service inspection on spark4

Date: 2026-11-02. The user authorized deployment on spark4 and removal of
competing workloads. Ten running VMs in the older NICo lab were stopped;
their definitions and disks remain. Two host VMs stopped gracefully. A DPU
shutdown timed out, so the remaining eight VMs were force-stopped. Final
inventory confirms all ten are stopped. Unrelated host containers/services
were left running because stopping the VMs freed sufficient memory.

## Lab left available

- SSH alias: `spark4` (`dt-admin@spark4-shared.tail458c65.ts.net`).
- Directory: `/home/dt-admin/astra-lab`.
- VM: `astra-services`, ID `666c14bf-10f4-46aa-882b-948766bb8ee4`.
- Native ARM64 KVM, 4 vCPUs, 8 GiB RAM, AAVMF firmware, managed egress.
- Ubuntu 24.04 base image:
  `sha256:959fbe7c174708ca4c4d4a2c9c74543a4fb21db963daa5c13411b52a5d78a8a3`.
- Stock Docker `29.1.3-0ubuntu3~24.04.2`.
- Stock DOCA OVS common/switch `3.5.0052-1`; verbs/provider `2607.0.8-1`.
- Images use the ARM64 digests in [artifact discovery](astra-software-deliverables.md).

No DPF cluster was created this turn. Direct container startup was sufficient
to expose the immediate service prerequisites. This VM has no BF4/CX9 model
attached and is not a replacement for the two-node RDMA acceptance fixture.
No hardware-offload, BF4 ownership, plane-failover or GPU-memory claims follow
from this inspection.

## Results

| Service | Observed result |
| --- | --- |
| Weave DHCP | Running; stock `/vpcctl get-dhcp-config` succeeds and returns an empty configuration |
| Weave flow controller | DOCA OVS schema accepted and BoltDB initialized; exits with `interfaces list is required` because this inspection VM has no configured SuperNIC/underlay interfaces |
| Xplane | Stock binary starts, reads config and queries OVSDB; exits after discovering zero interfaces because no plane topology exists |

The stopped flow/Xplane containers and their logs are retained. DHCP is left
running without managed interfaces; this does not establish DHCP packet service
or any tenant attachment. No fabricated PCI identity, custom OVS schema,
patched service binary, or successful-control stub was used to bypass failures.

## Papercuts and concrete requirements

1. Plain `vm run` on this installed client did not supply ARM firmware, leaving
   the first guest spinning without boot/serial output. That new guest was
   removed and recreated from `astra-lab/vm.yaml` with explicit AAVMF, KVM and
   host CPU. Existing lab disks were not removed.
2. The Weave image's default user cannot write the host socket/state directories
   or access OVSDB. Its published chart specifies root. Matching that setting
   resolved the permissions failures.
3. Ubuntu's ordinary OVS schema lacks `Open_vSwitch.doca_initialized`. The
   stock Weave flow controller rejects it. Installing vendor DOCA OVS packages
   resolved schema validation and advanced startup to topology validation.
4. The DOCA 3.5 ARM64-DPU repository publishes its signing key as
   `nvidia-doca-debian-gpg-public-key.asc`, not `doca_keyring.gpg`. Apt signature
   checks remained enabled; packages came from the signed public repository:
   `https://linux.mellanox.com/public/repo/doca/3.5.0/ubuntu24.04/arm64-dpu/`.
5. Xplane's image has no `/bin/sh`. Its binary help works, and image-file
   inspection uses Docker export. The image includes `doca-xplane-client` and
   `doca-xplane-transport`; no additional transport artifact is assumed absent.
6. Xplane `3.5.0041` defaults to public gRPC address `127.0.0.1:50051` and
   backend socket `/var/run/xplane/grpc_backend.sock`. NICo's earlier client
   expects `/var/run/xplane/core.sock`; version/interface reconciliation remains
   required. This is not yet proof that its wire API is incompatible.
7. The Weave CLI consumes a service-generated DHCP token from its mounted
   runtime directory. It was not printed or exported with evidence. No
   YubiKey-backed secrets or registry credentials were accessed.
8. Bootstrap scripts must be passed as files: piping a script to a shell while
   invoking `vm shell` can let the guest command consume the remaining stdin.
   The image pulls were rerun from a file with stdin redirected explicitly.

## Reproduction and evidence

On spark4, `astra-lab/vm.yaml` records VM hardware. The directory also retains
`install-doca-ovs.sh`, `start-services.sh`, `inspect-services.sh`, `pull.sh` and
`collect.sh`. Startup scripts describe a fresh lab and are not generally
idempotent: named containers must not already exist. The initial inspection
script's shell-based file probe failed on the shell-less Xplane image; the
subsequent startup script's Docker export captured the file inventory.

Use the installed client for inspection:

```sh
ssh spark4 'vm shell astra-services -- sudo docker ps -a'
ssh spark4 'vm shell astra-services -- sudo docker exec astra-weave-dhcp /vpcctl get-dhcp-config'
```

Evidence is retained remotely at `/home/dt-admin/astra-lab/evidence/guest`
and locally at `/home/awrenn/tmp/astra-spark4/evidence/guest`. It includes logs,
stock CLI help, package versions, image inventory, config and the successful
DHCP API response. No runtime token files were copied. Local tmux logs use the
`astra-spark4-` prefix under `/home/awrenn/.local/state/codex-tmux/`.

The next integration work is to attach modeled NIC resources and expose the
actual underlay/plane/representor topology expected by stock Weave and Xplane,
then test a real control operation and its forwarding effect. Resolve the BF4
software/profile set before claiming the full ASTRA deployment is qualified.

The subsequent NIC-backed diagnostic is recorded in
[astra-nic-bringup.md](astra-nic-bringup.md). It passes stock Weave DHCP and
attachment-controlled forwarding; stock Xplane still requires a real multiport
SuperNIC topology.
