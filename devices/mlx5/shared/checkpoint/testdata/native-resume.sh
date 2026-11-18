#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
# Exercise the real native ABI against a captured, isolated launch fixture.
set -euo pipefail
if [ "$#" -ne 3 ]; then
 printf 'Usage: %s DEVICE.so ISOLATED-LAUNCH.json NATIVE-CHECKPOINT.json\n' "$0" >&2
 exit 2
fi
here=$(cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cc -Wall -Wextra -Werror -O2 "$here/native-resume.c" -ldl -o "$work/check-resume"
"$work/check-resume" "$1" "$2" "$3"
