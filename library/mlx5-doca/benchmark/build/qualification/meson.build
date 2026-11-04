# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
project('mlx5-doca-qualification', 'c', default_options: ['warning_level=2'])
sdk = '/opt/mellanox/doca'
flow = sdk / 'samples/doca_flow'
common = sdk / 'applications/common'
deps = [dependency('doca-common'), dependency('doca-flow'), dependency('doca-dpdk-bridge'), dependency('doca-argp'), dependency('libdpdk')]
executable('mlx5-flow-bench', ['benchmark.c', flow / 'flow_switch_single/flow_switch_single_main.c', flow / 'flow_common.c', flow / 'flow_switch_common.c', sdk / 'samples/common.c', common / 'dpdk_utils.c'],
  c_args: ['-DDOCA_ALLOW_EXPERIMENTAL_API', '-DUPSTREAM_DPDK_FOUND', '-Wno-missing-braces'],
  include_directories: include_directories(flow, sdk / 'samples', common), dependencies: deps, install: true)
