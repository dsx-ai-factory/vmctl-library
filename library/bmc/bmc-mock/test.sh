#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Runs the vm-bmc-mock adapter's tests, and upstream bmc-mock's own tests with
# the carried patch, in the same workspace the image build assembles.

set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

command -v cargo >/dev/null 2>&1 || {
  echo "required command is unavailable: cargo" >&2
  exit 1
}

work_dir=$(mktemp -d /tmp/vm-bmc-mock-test.XXXXXX)
[ -n "$work_dir" ] || {
  echo "could not create bmc-mock test directory" >&2
  exit 1
}
cleanup_dir=$work_dir
trap 'rm -rf -- "$cleanup_dir"' EXIT HUP INT TERM

source_dir=$(sh "$script_dir/assemble.sh" "$work_dir")
(
  cd -- "$source_dir"
  cargo test --locked --package vm-bmc-mock
  cargo clippy --locked --package vm-bmc-mock --all-targets -- -D warnings
  if command -v ipmitool >/dev/null 2>&1; then
    cargo test --locked --package bmc-mock
  else
    echo "warning: ipmitool is unavailable; skipping the upstream real-ipmitool integration" >&2
    cargo test --locked --package bmc-mock -- --skip real_ipmitool_resets_chassis
  fi
)
