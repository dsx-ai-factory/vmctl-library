#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Assembles the pinned infra-controller workspace with the vm-bmc-mock adapter
# as a member: verifies and extracts the pinned archive, applies the carried
# bmc-mock patch, copies the adapter to crates/vm-bmc-mock and applies its
# Cargo.lock.patch. Prints the workspace directory.

set -eu

if [ "$#" -ne 1 ]; then
  echo "usage: $0 WORK_DIRECTORY" >&2
  exit 2
fi
work_dir=$1

for command_name in curl sha256sum tar patch; do
  command -v "$command_name" >/dev/null 2>&1 || {
    echo "required command is unavailable: $command_name" >&2
    exit 1
  }
done

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/source.env"
adapter_dir=${BMC_ADAPTER_DIR:-$script_dir/../adapter}

archive=$work_dir/infra-controller.tar.gz
curl --fail --location --silent --show-error --retry 3 \
  "$BMC_MOCK_UPSTREAM_ARCHIVE_URL" \
  --output "$archive"
printf '%s  %s\n' "$BMC_MOCK_UPSTREAM_ARCHIVE_SHA256" "$archive" | \
  sha256sum --check >&2
tar -xzf "$archive" -C "$work_dir"

workspace=$work_dir/infra-controller-$BMC_MOCK_UPSTREAM_COMMIT
for required in crates/bmc-mock/Cargo.toml Cargo.lock; do
  [ -f "$workspace/$required" ] || {
    echo "pinned archive is missing $required" >&2
    exit 1
  }
done
if [ -e "$workspace/crates/vm-bmc-mock" ]; then
  echo "pinned archive already contains crates/vm-bmc-mock" >&2
  exit 1
fi

# Vendor behavior still carried on upstream bmc-mock; see README.md.
for patch_file in hpe-warm-reset.patch; do
  patch --batch --fuzz=0 --directory "$workspace" -p1 \
    <"$script_dir/$patch_file" >&2
done

mkdir "$workspace/crates/vm-bmc-mock"
for name in Cargo.toml src testdata; do
  if [ -e "$adapter_dir/$name" ]; then
    cp -R "$adapter_dir/$name" "$workspace/crates/vm-bmc-mock/$name"
  fi
done
patch --batch --fuzz=0 --directory "$workspace" -p1 \
  <"$adapter_dir/Cargo.lock.patch" >&2

printf '%s\n' "$workspace"
