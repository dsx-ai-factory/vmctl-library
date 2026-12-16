<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# NICo images

NICo images package [NVIDIA Infra Controller](https://github.com/dsx-ai-factory/infra-controller)
and its supporting software for
labs that discover, provision, and allocate machines. Use them when you want
to explore the control plane as part of the topology.

## Choose the role

The image family separates reusable software layers from running services.
Shared layers contain controller prerequisites and application images.
Control-plane images add provisioning services, while lab images add the
artifacts used by a complete experiment. PXE variants support network-boot
provisioning.

Choose the architecture and provisioning path used by your lab. The
[recipes](../../library/nico/) include amd64 and arm64 variants; their names
and parents identify the components to build.

## Reuse the image layers

![NICo prerequisites and application layers extend Ubuntu; DPF and PXE control planes share those layers, and the lab image extends the DPF control plane.](diagrams/nico-layers.svg)

Arrows mean “build a child from this parent,” not network traffic. Both amd64
and arm64 recipes follow these roles.

## DPF chart registry

The lab reserves TCP NodePort 32443 during the image build. On first boot,
the management cluster runs the HTTPS proxy using the IPv4 ClusterIP of the
registry Service. The host in `NICO_DPF_HELM_REPOSITORY` must be an IPv4
address or DNS name that reaches the lab node. The proxy certificate covers
that host.

The lab checks the 30-day certificate daily with `nico-registry-renew.timer`.
With seven days or less remaining, it rolls out a DPF controller trust bundle
containing both certificates before changing the proxy Secret. It removes the
old certificate from the bundle only after the proxy rollout and HTTPS check
succeed. If the Secret changed, retries reuse the pending certificate while
it remains valid. If it expired while the lab was offline, the lab issues a
fresh certificate and keeps the earlier certificates in the bundle until the
proxy rollout and HTTPS check succeed. A failed renewal retries after
15 minutes. Inspect `journalctl -u nico-registry-renew.service` in the lab VM
if chart requests fail during renewal.

## Discovery image

The lab image builds the ARM64 Scout discovery image from NICo's own recipe
at the pinned revision. That recipe covers the mkosi configuration and
profiles, the staged helper files, the Scout package and its maintainer
scripts, and the pre-start script. A host boots it and is discovered by NICo
as a physical machine would be.

The lab changes only the postinstall, through the MIT-authored transformation
`boot-artifacts/prepare-scout.py`, which verifies the upstream file checksum
before applying the lab additions. The discovery image omits physical GPU
packages and services. It retains Scout, NIC inventory, kernel-module and
shared-library checks, and the lab's DHCP network for the hosts' MAC addresses.

## Try a complete topology

Start with the [NICo local lab](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/nico-local)
to see the controller alongside compute nodes, DPUs, management controllers,
and switches. Adapt that topology to the behavior you want to investigate.
