#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Inspect only PCC metadata in the private, offline KVM test payload."""
import base64,json,mmap,pathlib,sys,zlib
root=pathlib.Path(sys.argv[1]);bundle=json.loads((root/'bundle.json').read_text())
spec=bundle['machines']['checkpoint-rdma-b'];path=root/spec['files']['execution.bin']['path']
needle=b'"pccResponder":';found=[]
def inspect(data):
 offset=0
 while (start:=data.find(needle,offset))>=0:
  start+=len(needle);offset=start
  if data[start:start+1]!=b'{':continue
  state,_=json.JSONDecoder().raw_decode(data[start:start+1048576].decode('utf-8',errors='replace'))
  assert state['Limit']==256 and state['Timeout']==1000000000,state
  found.append({'limit':state['Limit'],'pending':len(state['Queue'])})
with path.open('rb') as source,mmap.mmap(source.fileno(),0,access=mmap.ACCESS_READ) as data:
 inspect(data)
 # Large NIC states use a bounded gzip envelope inside the native JSON state.
 offset=0;marker=b'{"Version":2,"Encoding":"gzip","Size":'
 while (start:=data.find(marker,offset))>=0:
  end=data.find(b'"}',start,start+(64<<20));assert end>=0,'truncated compressed NIC envelope'
  offset=end+2;s=json.loads(data[start:offset])
  assert 0<s['Size']<=256<<20
  decoder=zlib.decompressobj(31)
  raw=decoder.decompress(base64.b64decode(s['Data'],validate=True),s['Size']+1)
  assert len(raw)==s['Size'] and decoder.eof and not decoder.unconsumed_tail and not decoder.unused_data
  inspect(raw)
assert found,'capture omitted the allocated PCC responder'
print('Verified captured PCC responders:',json.dumps(found))
