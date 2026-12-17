# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
# RV64IC test: sum a descending loop, exercise sign/zero extension and word ops.
.option rvc
.text
.globl _start
_start:
 c.li a0, 5
 c.li a1, 0
loop:
 c.add a1, a0
 c.addi a0, -1
 c.bnez a0, loop
 sd a1, 0(a2)
 c.li a3, -1
 sb a3, 8(a2)
 lbu a4, 8(a2)
 lb a5, 8(a2)
 c.addiw a3, 1
 addiw a6, a5, 1
 slli a7, a4, 32
 sraiw a7, a7, 1
 c.ebreak
