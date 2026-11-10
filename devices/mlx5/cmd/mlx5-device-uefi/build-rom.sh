#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail

directory=$(cd -- "$(dirname -- "$0")" && pwd)
pci_id=${1:-15b3a2dc}
case "$pci_id" in 15b3a2dc|15b3a2df) ;; *) echo "unsupported PCI ID: $pci_id" >&2; exit 1 ;; esac
revision=6262f1081fe185564e8ec8365a1d23597ec6e6f5
archive_sha=45c95080cb42b4d8e4c29fca353bd7abdb506066c788f6a036d5c5840c42e890
url="https://codeload.github.com/ipxe/ipxe/tar.gz/$revision"
rom_directory="$directory/../../shared/optionrom/rom/$pci_id"
work=${IPXE_BUILD_DIR:-"$directory/.work"}
mkdir -p "$work" "$rom_directory"
if [[ ! -f "$work/ipxe.tar.gz" ]]; then
    curl --fail --location --retry 3 "$url" --output "$work/ipxe.tar.gz"
fi
printf '%s  %s\n' "$archive_sha" "$work/ipxe.tar.gz" | sha256sum --check --status
driver_transform="$directory/prepare-driver.py"
transform_sha=$(sha256sum "$driver_transform" | cut -d ' ' -f 1)
driver_patches=("$directory"/patches/*.patch)
patch_sha=$(cat "${driver_patches[@]}" | sha256sum | cut -d ' ' -f 1)
source_dir="$work/ipxe-$revision-$transform_sha-$patch_sha"
if [[ ! -d "$source_dir" ]]; then
    staging=$(mktemp -d "$work/.ipxe-prepared.XXXXXX")
    trap 'rm -rf -- "$staging"' EXIT
    tar -xzf "$work/ipxe.tar.gz" --strip-components=1 -C "$staging"
    python3 "$driver_transform" "$staging/src/drivers/infiniband/golan.c"
    for driver_patch in "${driver_patches[@]}"; do
        patch --batch --forward -p1 -d "$staging" < "$driver_patch"
    done
    mv "$staging" "$source_dir"
    trap - EXIT
fi
python3 "$directory/test-driver-dispatch.py" "$source_dir/src/drivers/infiniband/golan.c"
python3 "$directory/test-command-address.py" "$source_dir/src/drivers/infiniband/golan.c"
python3 "$directory/test-capability-byteorder.py" "$source_dir/src/drivers/infiniband/golan.c"
cross=${CROSS:-}
if [[ $(uname -m) != aarch64 && -z $cross ]]; then cross=aarch64-linux-gnu-; fi
make -C "$source_dir/src" -j "${IPXE_JOBS:-2}" \
    CROSS="$cross" bin-arm64-efi/${pci_id}.efirom \
    CONFIG=qemu DEBUG="${IPXE_DEBUG:-}" VERSION="mlx5-rom-${revision:0:12}"
install -m 0644 "$source_dir/src/bin-arm64-efi/${pci_id}.efirom" "$rom_directory/${pci_id}.efirom"
install -m 0644 "$source_dir/COPYING" "$rom_directory/COPYING.ipxe"
python3 - "$rom_directory" "$url" "$revision" "$archive_sha" "${IPXE_DEBUG:-}" "$directory/patches" "$pci_id" "$transform_sha" <<'PY'
import hashlib, json, pathlib, sys
root = pathlib.Path(sys.argv[1])
data = (root / (sys.argv[7] + '.efirom')).read_bytes()
(root / 'SOURCE.json').write_text(json.dumps(dict(
    project='iPXE', source_url=sys.argv[2], revision=sys.argv[3],
    archive_sha256=sys.argv[4], debug=sys.argv[5],
    transforms=[dict(name='prepare-driver.py', sha256=sys.argv[8])],
    patches=[dict(name=p.name, sha256=hashlib.sha256(p.read_bytes()).hexdigest())
             for p in sorted(pathlib.Path(sys.argv[6]).glob('*.patch'))],
    target='bin-arm64-efi/' + sys.argv[7] + '.efirom', config='qemu',
    rom_sha256=hashlib.sha256(data).hexdigest(),
    rom_bytes=len(data)), indent=2) + '\n')
PY
printf 'Built driver-only ARM64 option ROM: %s\n' "$rom_directory/${pci_id}.efirom"
