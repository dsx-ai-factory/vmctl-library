#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

export DEBIAN_FRONTEND=noninteractive
# Ubuntu's unattended-upgrades may hold the dpkg lock right after boot;
# wait for it instead of failing the build.
apt_get() {
  apt-get -o DPkg::Lock::Timeout=600 "$@"
}
source_dir=/tmp/rms-source

cloud-init status --wait
apt_get update
apt_get install -y --no-install-recommends ca-certificates curl openssl podman

. "$source_dir/source.env"
work_dir=$(mktemp -d /tmp/rms-build.XXXXXX)
trap 'rm -rf -- "$work_dir"' EXIT
curl --fail --location --silent --show-error --retry 3 \
  "$NV_RMS_ARCHIVE_URL" --output "$work_dir/nv-rms.tar.gz"
printf '%s  %s\n' "$NV_RMS_ARCHIVE_SHA256" "$work_dir/nv-rms.tar.gz" | sha256sum --check
tar -xzf "$work_dir/nv-rms.tar.gz" -C "$work_dir"
workspace=$work_dir/nv-rms-$NV_RMS_COMMIT
test -f "$workspace/crates/rackmanagementservice/Cargo.toml"
podman build --file "$source_dir/Containerfile" \
  --output "type=local,dest=$work_dir/out" "$workspace"

install -m 0755 "$work_dir/out/rackmanagementservice" /usr/local/bin/rackmanagementservice
install -m 0755 "$work_dir/out/rack_manager_client" /usr/local/bin/rack_manager_client
install -d -m 0755 /etc/rms
install -m 0644 "$source_dir/rms.service" /etc/systemd/system/rms.service
# The first-boot hook writes the configuration for the deployment and starts RMS.
install -m 0755 "$source_dir/first-boot.sh" /usr/local/libexec/vm-first-boot

podman system reset --force
apt_get purge -y --auto-remove podman
apt_get clean
rm -rf "$source_dir"

cloud-init clean --logs
rm -f /var/lib/dbus/machine-id
truncate -s 0 /etc/machine-id
