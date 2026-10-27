#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Builds the guest NVML stack into OUTPUT for this machine's architecture:
#   OUTPUT/usr/bin/nvidia-smi                       NVIDIA's, unmodified
#   OUTPUT/usr/lib/<multiarch>/libnvidia-ml.so.*    Mokka's mock NVML, patched
#   OUTPUT/usr/share/nvml-mock/profiles/gb200.yaml  Mokka's GB200 tray profile
# Downloads are verified against sources.env. Requires Go, gcc, make, curl,
# patch and dpkg-deb.
#
#   build.sh OUTPUT
set -euo pipefail
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
output=${1:?usage: build.sh OUTPUT}
# shellcheck source=sources.env
. "$here/sources.env"

case $(uname -m) in
  aarch64) utils_url=$NVIDIA_UTILS_ARM64_URL utils_sha=$NVIDIA_UTILS_ARM64_SHA256 multiarch=aarch64-linux-gnu ;;
  x86_64) utils_url=$NVIDIA_UTILS_AMD64_URL utils_sha=$NVIDIA_UTILS_AMD64_SHA256 multiarch=x86_64-linux-gnu ;;
  *) printf 'unsupported architecture\n  expected: aarch64 or x86_64\n  actual: %s\n' "$(uname -m)" >&2; exit 1 ;;
esac

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

fetch() {
  curl -fsSL --retry 3 -o "$2" "$1"
  if ! printf '%s  %s\n' "$3" "$2" | sha256sum -c --quiet -; then
    printf 'download checksum mismatch\n  url: %s\n  expected sha256: %s\n' "$1" "$3" >&2
    return 1
  fi
}

fetch "$MOKKA_ARCHIVE_URL" "$work/mokka.tar.gz" "$MOKKA_ARCHIVE_SHA256"
mkdir "$work/mokka"
tar -C "$work/mokka" --strip-components=1 -xzf "$work/mokka.tar.gz"
for p in "$here"/*.patch; do
  patch -d "$work/mokka" -p1 --forward --quiet <"$p"
done
# Name the library after the driver version nvidia-smi and the profile report.
lib_version=${NVIDIA_UTILS_VERSION%%-*}
# go-nvml declares deprecated NVML calls that the mock still implements.
CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} -Wno-deprecated-declarations" \
  make -C "$work/mokka/pkg/gpu/mocknvml" NO_PADDING=1 LIB_VERSION="$lib_version" >/dev/null

fetch "$utils_url" "$work/nvidia-utils.deb" "$utils_sha"
dpkg-deb -x "$work/nvidia-utils.deb" "$work/utils"

install -d "$output/usr/bin" "$output/usr/lib/$multiarch" "$output/usr/share/nvml-mock/profiles"
install -m 0755 "$work/utils/usr/bin/nvidia-smi" "$output/usr/bin/nvidia-smi"
lib=libnvidia-ml.so.$lib_version
install -m 0644 "$work/mokka/pkg/gpu/mocknvml/$lib" "$output/usr/lib/$multiarch/$lib"
ln -sf "$lib" "$output/usr/lib/$multiarch/libnvidia-ml.so.1"
install -m 0644 "$work/mokka/deployments/nvml-mock/helm/nvml-mock/profiles/gb200.yaml" \
  "$output/usr/share/nvml-mock/profiles/gb200.yaml"
