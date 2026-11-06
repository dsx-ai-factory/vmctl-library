# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: Apache-2.0
set -eu
truncate -s 0 /dev/shm/mock-gpu.bin
truncate -s 8388608 /dev/shm/mock-gpu.bin
printf 0xa5a5a5a5 > /tmp/destination-pattern.txt
