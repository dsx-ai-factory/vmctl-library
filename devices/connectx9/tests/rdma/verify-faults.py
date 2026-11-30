# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Require observed injections, not just an enabled configuration flag."""
import pathlib,re,sys
root=pathlib.Path(sys.argv[1])
for node in ('connectx9-a','connectx9-b'):
 text=(root/f'{node}-runtime.log').read_text()
 rows=re.findall(r'RDMA_TEST_FAULTS \{([^}]+)\}',text)
 if not rows: raise SystemExit(f'{node}: missing fault counters')
 counts=dict((key,int(value)) for key,value in re.findall(r'(\w+):(\d+)',rows[-1]))
 for key in ('DataDropped','ACKDropped','Reordered','Duplicated'):
  if counts.get(key,0)<=0: raise SystemExit(f'{node}: {key} was not exercised')
 print(node,counts)
