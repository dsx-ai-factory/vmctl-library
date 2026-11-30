#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# Exercise both runtime profiles; connectx9 selects tests only, never production code.
set -euo pipefail
if [[ $# != 1 ]]; then
    echo "usage: $0 /path/to/compatible/core" >&2
    exit 2
fi
root=$(cd -- "$(dirname -- "$0")/.." && pwd)
core=$(cd -- "$1" && pwd)
workspace=$(mktemp --suffix=.work)
trap 'rm -f -- "$workspace" "$workspace.sum"' EXIT
python3 - "$root" "$core" "$workspace" <<'PY'
import json, pathlib, sys
root, core, workspace = map(pathlib.Path, sys.argv[1:])
modules = ('devices/mlx5/shared', 'devices/bf4', 'devices/connectx9',
           'devices/mlx5', 'devices/mlx5/docaflow')
workspace.write_text('go 1.26.10\nuse (\n' + '\n'.join(json.dumps(str(root / m)) for m in modules) +
                     '\n)\nreplace github.com/NVIDIA/vmctl v0.0.0 => ' + json.dumps(str(core)) + '\n')
PY
for pci_id in 15b3a2dc 15b3a2df; do
    bash "$root/devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh" "$pci_id"
done
python3 "$root/devices/mlx5/shared/dpalibrary/prepare.py"
export GOWORK=$workspace
for module in devices/mlx5/shared devices/mlx5/docaflow; do
    go -C "$root/$module" test ./...
done
go -C "$root/devices/mlx5/shared" test -tags connectx9 ./model ./functionpeer
go -C "$root/devices/mlx5/shared" test -race ./model ./functionpeer ./hws ./rc ./steering
go -C "$root/devices/mlx5/shared" test -race -tags connectx9 ./model ./functionpeer
for dev in mlx5 bf4 connectx9; do
    python3 "$root/scripts/stage-weave-device.py" "$dev" --core "$core"
    GOWORK=off go -C "$root/build/$dev" test ./...
    entry=$dev
    if [[ $dev == mlx5 ]]; then entry=mlx5-direct; fi
    GOWORK=off go -C "$root/build/$dev" build -buildmode=c-shared -trimpath \
        -buildvcs=false -ldflags=-buildid= -o "$root/build/$dev.so" "./cmd/$entry"
done
