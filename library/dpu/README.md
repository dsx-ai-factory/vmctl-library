<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Native DPU image

`library/dpu` owns the shared Ubuntu 24.04 ARM64 DPU OS used by NICo-local and
DPF. It includes the vendor mlx5/MFT driver and tools, DOCA OVS, Kubernetes
v1.34/containerd prerequisites, native interface and switchdev setup, Scout,
firmware-media and status helpers, and the shared first-boot implementation.
Runtime names retain `nico-local-` for compatibility with existing flavors and
provisioning hooks; their implementations now belong to this image.

The image does not install the NVUE or Flint shims, the software mlx5 backend,
its saved OVS binaries, Podman, or the packet-DMA module. Native HBN configuration
directories, including `nvue.d`, are retained for the real HBN payload; these are
not the removed NVUE shim. Vendor `/usr/bin/flint` is the firmware query tool.

## Image and deployment boundary

The image installs `/usr/local/libexec/vm-dpu-first-boot` but does not replace the
base OS first-boot hook or bake in a site identity. A deployment child supplies:

- `/etc/vm/nico-local-defaults` with its default control-plane and service routes.
- A first-boot hook invoking `/usr/local/libexec/vm-dpu-first-boot`.
- Optional lab-only SSH/account overrides.

The shared hook reads the defaults first and `/etc/vm/environment` second, so
runtime values override defaults. Existing identity and provisioning inputs
include `DPU_FACTORY_MAC`, `DPU_CONTROL_MODE=dpf`, `NICO_CORE_API`,
`NICO_PXE_URL`, `NICO_DPF_REGISTRY`, `NICO_SITE_ADMIN_PREFIX`, and
`NICO_SITE_BMC_GATEWAY`. `DPU_MACHINE_INTERFACE_ID` may be supplied or discovered
from NICo. Deployment route defaults must also supply
`NICO_KUBERNETES_SERVICE_CIDR`, `NICO_BOOTSTRAP_SERVICE_CIDR`, and
`NICO_BOOTSTRAP_SERVICE_GATEWAY`. These are guest environment values, not new
stack YAML fields. No stack schema changes are required.

The current native virtual hardware layout retains PFs at `0000:03:00.0/1`
and the existing host/admin/fabric interface discovery contract. Builds without
those PFs skip native hardware initialization. Vendor OVS starts after the
native initializer writes `/run/nico-native-ovs-configured`; DPF retains kubelet,
SF, service-port, and flow ownership. Build-time readiness verifies installed
runtime components, not tenant provisioning or forwarding.

## Build and adoption

All recipe-owned files live inside `build/`. Source preparation stages the three
Go firmware/hardware helpers plus their dependencies; compilation and the Scout
build occur inside the image recipe after cache lookup. The input-staging
script currently references `scripts/stage-go-source.py`, which is missing
from this Library checkout. A direct full image build is not yet qualified.

Successful native-runtime installation writes `/usr/share/vm/dpu-runtime` with
`native-v1`. Both example children require this marker before applying their
configuration. Rebuild the changed library parent using the normal image cache,
then rebuild children; children do not rebuild their parents. An old software
parent is rejected rather than repaired or stripped by a child. Existing running
VMs are unchanged until recreated. No artifacts have been published by this
change, and no live native boot has been claimed.

From the Library repository root, run the host-only regressions with:

```sh
bash library/dpu/test.sh
```

They use isolated fixtures and mocked external commands. The separate `services`
and `native-mst` acceptance cases require a prepared VM test host and are not
part of this host-only command.
