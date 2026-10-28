<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# NICo with the Rack Management Service (ARM64)

A layer that adds the Rack Management Service (RMS) to an installed ARM64 NICo
control plane, so NICo manages NVLink switch trays through RMS. It has no fixed
parent; pass the control plane you run:

```sh
vm image build -t my-lab/control-plane-rms:latest \
  --from library/nico-dpf-arm64:latest \
  library/nico/rms-arm64/build
```

## What it does

At build time, on the running parent:

- builds the RMS API server image from the nv-rms source pinned in
  `build/source.env`, and pushes it to the control plane's registry;
- installs nv-rms's `rack-manager` chart as NICo's `setup.sh` does (phase 5c),
  with NICo's `rms.yaml` values. RMS drives switches over mTLS: it installs the
  Vault-issued switch identity `nico_rms_switch_dns_domain` and uses its own
  client identity. Every NICo install already has the RMS database
  prerequisites; the layer waits for their credentials.

NICo regenerates its core Helm values whenever the control plane applies the
VM's topology, at the stack's first boot. The layer wraps that preparation
(`/usr/local/libexec/vm-nico-prepare-core-values`), so every preparation also:

- enables the component manager with switches through RMS, and compute trays
  and power shelves `mock`;
- enables NICo's RMS client and its own NVSwitch client certificate
  (`spiffe://nico.local/nico-system/sa/nico-api`);
- appends to the site configuration `[switch_state_controller]` (RMS binds
  certificates to NVUE and NMX-C) and `[nvlink_config]` (NMX-C over mTLS,
  verifying switches as `nico_rms_switch_dns_domain`);
- appends the site's own TOML, such as rack profiles.

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `nico_rms_switch_dns_domain` | `nvswitch.nico.test` | Server name RMS installs on every switch and NICo verifies. |
| `inputs/site-config.toml` (`nico_rms_site_config` in `build-inputs.json`) | none | Site configuration appended after the layer's own tables. It may not declare `[switch_state_controller]` or `[nvlink_config]`. Stage it inside the build directory before the build; it may be empty. |
| `nico_build_cpus`, `nico_build_memory_mib` | 16, 32768 | The build VM, which compiles RMS. |

The readiness probe requires NICo's API, REST API and RMS rollouts, and the
parent's ready marker. On a NICo-local lab parent it also runs the lab's
published-services check.

## Tests

```sh
python3 -m unittest discover -s library/nico/rms-arm64/tests/unit
```

The unit tests cover the value edits and the preparation wrapper. The
`nico-local` example's NVLink lab exercises the layer end to end.
