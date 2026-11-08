#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Exercise the pinned driver's command queue setup above and below 4 GiB."""
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile

source = Path(sys.argv[1]).read_text()
start = source.index('static inline int golan_cmd_init (')
opening = source.index('{', start)
depth = 1
end = opening + 1
while depth:
    depth += (source[end] == '{') - (source[end] == '}')
    end += 1
function = source[start:end]
prefix = r'''
#include <assert.h>
#include <errno.h>
#include <stdint.h>
#include <stddef.h>
#include <stdio.h>
#include <endian.h>
#define GOLAN_PAGE_SIZE 4096
#define cpu_to_be32 htobe32
#define be32_to_cpu be32toh
#define DBGC(...) do {} while (0)
#define wmb() do {} while (0)
struct iseg { uint32_t cmdq_addr_h, cmdq_addr_l_sz; };
struct golan {
 struct { void *addr; unsigned log_stride, size; } cmd;
 struct { void *inbox, *outbox; } mboxes;
 struct iseg *iseg;
};
static uint64_t bus_address;
static void *malloc_phys(size_t size, size_t align) {
 assert(size == GOLAN_PAGE_SIZE && align == GOLAN_PAGE_SIZE);
 return (void *)(uintptr_t)bus_address;
}
static void free_phys(void *p, size_t size) { (void)p; (void)size; }
static uint64_t virt_to_bus(void *p) { return (uintptr_t)p; }
static uint32_t readl(uint32_t *p) { return *p; }
static void writel(uint32_t v, uint32_t *p) { *p = v; }
'''
suffix = r'''
int main(void) {
 const uint64_t addresses[] = {0x12345000, 0x123450000, 0xf234500000};
 for (size_t i = 0; i < sizeof(addresses)/sizeof(addresses[0]); i++) {
  struct iseg registers = {.cmdq_addr_l_sz = cpu_to_be32(0x56)};
  struct golan device = {.iseg = &registers};
  bus_address = addresses[i];
  assert(golan_cmd_init(&device) == 0);
  uint64_t programmed = ((uint64_t)be32_to_cpu(registers.cmdq_addr_h) << 32)
                      | be32_to_cpu(registers.cmdq_addr_l_sz);
  assert(programmed == bus_address && "command queue DMA address truncated");
  assert(device.cmd.log_stride == 6 && device.cmd.size == 32);
 }
 puts("PASS: command queue DMA preserves all 64 address bits");
}
'''
with tempfile.TemporaryDirectory(prefix='ipxe-command-address-') as tmp:
    root = Path(tmp)
    (root/'test.c').write_text(prefix + function + suffix)
    subprocess.run(shlex.split(os.environ.get('HOST_CC', 'cc')) +
                   ['-Wall', '-Wextra', '-Werror', str(root/'test.c'), '-o', str(root/'test')], check=True)
    subprocess.run([str(root/'test')], check=True)
