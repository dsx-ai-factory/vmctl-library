#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

# Builds the VM BMC image: the vm-bmc-mock adapter on the pinned upstream
# bmc-mock library, assembled by assemble.sh and compiled by Containerfile.

set -eu

if [ "$#" -ne 1 ] && { [ "$#" -ne 2 ] || [ "$2" != --local ]; } && { [ "$#" -ne 3 ] || [ "$2" != --archive ]; }; then
  echo "usage: $0 IMAGE_REFERENCE [--local | --archive OUTPUT.tar]" >&2
  exit 2
fi

image_reference=$1
case "$image_reference" in
  *[!A-Za-z0-9._:/@-]*|'')
    echo "invalid bmc-mock image reference" >&2
    exit 2
    ;;
esac

if [ -n "${BMC_MOCK_PLATFORM:-}" ]; then
  bmc_mock_platform=$BMC_MOCK_PLATFORM
else
  case "$(uname -m)" in
    x86_64|amd64) bmc_mock_platform=linux/amd64 ;;
    aarch64|arm64) bmc_mock_platform=linux/arm64 ;;
    *)
      echo "unsupported bmc-mock build architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
fi
case "$bmc_mock_platform" in
  linux/amd64|linux/arm64) ;;
  *) echo "BMC_MOCK_PLATFORM must be linux/amd64 or linux/arm64" >&2; exit 2 ;;
esac

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_dir/source.env"

engine=${BMC_MOCK_CONTAINER_ENGINE:-docker}
case $engine in docker|podman) ;; *) echo 'unsupported BMC container engine' >&2; exit 2;; esac
command -v "$engine" >/dev/null 2>&1 || {
  echo "required command is unavailable: $engine" >&2
  exit 1
}

work_dir=$(mktemp -d /tmp/vm-bmc-mock-build.XXXXXX)
[ -n "$work_dir" ] || {
  echo "could not create bmc-mock build directory" >&2
  exit 1
}
cleanup_dir=$work_dir
trap 'rm -rf -- "$cleanup_dir"' EXIT HUP INT TERM

# The pinned upstream workspace with the vm-bmc-mock adapter as a member.
source_dir=$(sh "$script_dir/assemble.sh" "$work_dir")

short_commit=$(printf '%s' "$BMC_MOCK_UPSTREAM_COMMIT" | cut -c1-12)
output_archive=
publish=false
if [ "$#" -eq 3 ]; then
  output_archive=$3
  case "$output_archive" in
    *,*) echo "archive path cannot contain commas" >&2; exit 2 ;;
  esac
  mkdir -p "$(dirname -- "$output_archive")"
  set -- --load
elif [ "$#" -eq 2 ]; then
  set -- --load
else
  publish=true
  set -- --push
fi
# Optional mirror settings (see Containerfile), passed only when set.
mirror_args=
for setting in RUST_IMAGE RUNTIME_IMAGE DEBIAN_MIRROR CARGO_REGISTRY; do
  eval "value=\${BMC_MOCK_$setting:-}"
  [ -n "$value" ] || continue
  case "$value" in
    *[!A-Za-z0-9._:/@+-]*) echo "invalid BMC_MOCK_$setting" >&2; exit 2 ;;
  esac
  mirror_args="$mirror_args --build-arg $setting=$value"
done
if [ "$engine" = podman ]; then
  # shellcheck disable=SC2086 # mirror_args holds validated words.
  podman build $mirror_args --platform "$bmc_mock_platform" \
    --build-arg "BUILDPLATFORM=$bmc_mock_platform" \
    --build-arg "TARGETPLATFORM=$bmc_mock_platform" \
    --build-arg "TARGETARCH=${bmc_mock_platform#linux/}" \
    --build-arg "VERSION=vm-adapter-$short_commit" \
    --build-arg "CI_COMMIT_SHORT_SHA=$short_commit" \
    --file "$script_dir/Containerfile" \
    --tag "$image_reference" "$source_dir"
  if [ "$publish" = true ]; then podman push "$image_reference"; fi
else
  # shellcheck disable=SC2086 # mirror_args holds validated words.
  docker buildx build --platform "$bmc_mock_platform" "$@" $mirror_args \
    --build-arg "VERSION=vm-adapter-$short_commit" \
    --build-arg "CI_COMMIT_SHORT_SHA=$short_commit" \
    --file "$script_dir/Containerfile" \
    --tag "$image_reference" "$source_dir"
fi
if [ -n "$output_archive" ]; then
  "$engine" image save --output "$output_archive" "$image_reference"
fi
