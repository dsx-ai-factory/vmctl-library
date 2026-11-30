#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Compile the pinned Golan capability setter and verify its wire byte order."""
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile

path = Path(sys.argv[1])
source = path.read_text()
start = source.index('static inline int golan_set_hca_cap(')
end = source.index('\n}\n', start) + 3
function = source[start:end]
header = path.with_name('CIB_PRM.h').read_text()
start = header.index('struct golan_hca_cap {')
end = header.index('} __attribute ( ( packed ) );', start) + len('} __attribute ( ( packed ) );')
structure = header[start:end]
prefix = r"""
#include <assert.h>
#include <stdint.h>
#include <string.h>
#include <stdio.h>
#include <endian.h>
typedef uint8_t u8;
typedef uint16_t __be16;
typedef uint32_t __be32;
typedef uint64_t __be64;
#define cpu_to_be16 htobe16
#define cpu_to_be64 htobe64
#define be16_to_cpu be16toh
#define be32_to_cpu be32toh
#define DBGC(...) do {} while (0)
#define GOLAN_LOG_MAX_QP 1
#define GOLAN_DEV_CAP_FLAG_CMDIF_CSUM (1ULL << 46)
#define GOLAN_CMD_OP_SET_HCA_CAP 0x109
#define DEF_CMD_IDX 0
#define GEN_MBOX 1
#define NO_MBOX 0
"""
mocks = r"""
struct golan { struct golan_hca_cap caps; };
struct golan_cmd_layout { int unused; };
struct golan_cmd_set_hca_cap_mbox_in { struct golan_hca_cap caps; };
struct golan_cmd_set_hca_cap_mbox_out { int unused; };
static struct golan_cmd_layout command;
static struct golan_hca_cap inbox;
#define GET_INBOX(g, kind) (&inbox)
#define GOLAN_PRINT_RC_AND_CMD_STATUS do { (void)cmd; } while (0)
static struct golan_cmd_layout *write_cmd(struct golan *g, ...) { (void)g; return &command; }
static int send_command_and_wait(struct golan *g, ...) { (void)g; return 0; }
"""
suffix = r"""
int main(void) {
 struct golan device;
 memset(&device, 0x3c, sizeof(device));
 device.caps.flags = cpu_to_be64((1ULL << 46) | (1ULL << 17));
 device.caps.log_max_qp = cpu_to_be16(0x800c);
 struct golan_hca_cap expected = device.caps;
 expected.flags = cpu_to_be64(1ULL << 17);
 expected.log_max_qp = cpu_to_be16(0x8001);
 expected.uar_page_sz = 0;
 assert(golan_set_hca_cap(&device) == 0);
 assert(memcmp(&inbox, &expected, sizeof(expected)) == 0 && "capability fields must retain wire byte order");
 puts("PASS: capability updates preserve big-endian fields and unrelated bits");
}
"""
with tempfile.TemporaryDirectory(prefix='ipxe-capability-byteorder-') as tmp:
    root = Path(tmp)
    (root/'test.c').write_text(prefix + structure + mocks + function + suffix)
    subprocess.run(shlex.split(os.environ.get('HOST_CC', 'cc')) +
                   ['-Wall', '-Wextra', '-Werror', str(root/'test.c'), '-o', str(root/'test')], check=True)
    subprocess.run([str(root/'test')], check=True)
