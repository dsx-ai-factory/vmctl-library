#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Assembles the pinned infra-controller workspace with the nvos-sim crate and
# compiles it in the pinned toolchain container. Runs inside the image build.

set -eu

if [ "$#" -ne 1 ]; then
  echo "usage: $0 OUTPUT_DIRECTORY" >&2
  exit 2
fi
output_dir=$1

for command_name in curl sha256sum tar patch podman; do
  command -v "$command_name" >/dev/null 2>&1 || {
    echo "required command is unavailable: $command_name" >&2
    exit 1
  }
done

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/source.env"

work_dir=$(mktemp -d /tmp/nvos-sim-build.XXXXXX)
trap 'rm -rf -- "$work_dir"' EXIT HUP INT TERM

archive=$work_dir/infra-controller.tar.gz
curl --fail --location --silent --show-error --retry 3 \
  "$NVSWITCH_UPSTREAM_ARCHIVE_URL" --output "$archive"
printf '%s  %s\n' "$NVSWITCH_UPSTREAM_ARCHIVE_SHA256" "$archive" | sha256sum --check
tar -xzf "$archive" -C "$work_dir"

workspace=$work_dir/infra-controller-$NVSWITCH_UPSTREAM_COMMIT
for required in crates/nmxc-mock/Cargo.toml crates/libnmxc/Cargo.toml Cargo.lock; do
  [ -f "$workspace/$required" ] || {
    echo "pinned archive is missing $required" >&2
    exit 1
  }
done
if [ -e "$workspace/crates/nvos-sim" ]; then
  echo "pinned archive already contains crates/nvos-sim" >&2
  exit 1
fi

cp -R "$script_dir/nvos-sim" "$workspace/crates/nvos-sim"
patch --batch --fuzz=0 --directory "$workspace" -p1 \
  <"$script_dir/nvos-sim/Cargo.lock.patch"

podman build --file "$script_dir/Containerfile" \
  --output "type=local,dest=$output_dir" "$workspace"
[ -x "$output_dir/nvos-sim" ] || {
  echo "nvos-sim build produced no executable" >&2
  exit 1
}
