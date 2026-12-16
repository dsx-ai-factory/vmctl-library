# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

import json,re,pathlib
import subprocess
base=pathlib.Path(__file__).resolve().parents[2]
T=json.loads(subprocess.check_output(['go','run',str(pathlib.Path(__file__).with_name('types.go')),str(base)]))
selection=json.loads((base/'checkpoint_fields.json').read_text())
foreign=json.loads(pathlib.Path(__file__).with_name('foreign_types.json').read_text())
used=set();serial=0
external={'rc.AdaptiveRetry':('rc.RetryCheckpoint','rc.RestoreRetry'),'rc.TransmitWindow':('rc.TransmitCheckpoint','rc.RestoreTransmit'),'rc.Window[roce.Packet]':('rc.WindowCheckpoint[roce.Packet]','rc.RestoreWindow[roce.Packet]'),'*rc.Pacer':('*rc.PacerCheckpoint','rc.RestorePacer')}


def split(t):
 if t.startswith('*'):return 'ptr',t[1:]
 if t.startswith('[]'):return 'slice',t[2:]
 if t.startswith('['):i=t.index(']');return 'array',t[1:i],t[i+1:]
 if t.startswith('map['):
  n=1;i=4
  while n:
   if t[i]=='[':n+=1
   elif t[i]==']':n-=1
   i+=1
  return 'map',t[4:i-1],t[i:]
 return 'named',t

def fields(n):
 indexed={f['name']:f for f in T[n]['fields']}
 return [indexed[name] for name in selection[n]]
def dt(t):
 if t=='*pcc.Responder':return '*pcc.ResponderCheckpoint'
 if t=='*rc.Pacer':return 'int'
 if t in foreign:return foreign[t]['dto']
 if t.startswith('*') and t[1:] in foreign:return 'int'
 if t=='dpa.Handle':return t
 if t in external:return external[t][0]
 p=split(t);kind=p[0]
 if kind=='ptr':
  v=p[1]
  if v in T and 'fields' in T[v]:visit(v);return 'int'
  return '*'+dt(v)
 if kind=='slice':return '[]'+dt(p[1])
 if kind=='array':return '['+p[1]+']'+dt(p[2])
 if kind=='map':return '[]struct { Key '+dt(p[1])+'; Value '+dt(p[2])+' }'
 v=p[1]
 if v in T and 'fields' in T[v]:visit(v);return 'checkpoint'+v
 if v in T and v not in ('dmaRing','prebootState') and ('.' in T[v]['type'] or T[v]['type'].startswith('interface')):raise ValueError(('alias',v,T[v]))
 if '.' in v and v not in ('time.Time','dmaRing','sfstate.State','portqos.Port','functioncontrol.VportSnapshot','functioncontrol.VFGUIDPolicy') or 'func(' in v or v=='any':raise ValueError(('unsafe',v))
 return v

def visit(n):
 if n in used:return
 used.add(n)
 for f in fields(n):dt(f['type'])
visit('Model')
visit('dpaHostWindow')
print('types',len(used), sorted(used))
# Every conversion is a fallible expression. Pointer nodes use a typed identity
# table to preserve sharing and cycles; only the explicit fields enter JSON.
def convert(t,x,decode=False):
 global serial
 if t=='*pcc.Responder':return 'pcc.RestoreResponder('+x+')' if decode else 'checkpointResponder(g,'+x+')'
 if t=='rc.Window[roce.Packet]' and not decode:return 'func()(rc.WindowCheckpoint[roce.Packet],error){s:='+x+'.Checkpoint();if g.configurationOnly{s.Pending=nil};return s,nil}()'
 if t=='*rc.Pacer':return ('loadCheckpointPacer' if decode else 'saveCheckpointPacer')+'(g,'+x+')'
 if t in foreign:return foreign[t]['decode' if decode else 'encode']+'(g,'+x+')'
 if t.startswith('*') and t[1:] in foreign:return foreign[t[1:]]['load' if decode else 'save']+'(g,'+x+')'
 if t in external:
  return external[t][1]+'('+x+')' if decode else 'func() ('+external[t][0]+',error){return '+x+'.Checkpoint('+('g.now' if t in ('rc.AdaptiveRetry','*rc.Pacer') else '')+'),nil}()'
 p=split(t);k=p[0];dest=t if decode else dt(t);src=dt(t) if decode else t
 if k=='named':
  if p[1] in used:return ('decode' if decode else 'encode')+p[1]+'(g,'+x+')'
  return f'func() ({dest},error) {{ return {x},nil }}()'
 if k=='ptr' and p[1] in used:return ('load' if decode else 'save')+p[1]+'(g,'+x+')'
 serial+=1;i=str(serial);v='v'+i;r='r'+i
 if k=='ptr':
  body=f'if {v}==nil {{return nil,nil}}; item,err:={convert(p[1],"*"+v,decode)};if err!=nil{{return nil,err}};return &item,nil'
 elif k in ('array','slice'):
  elem=p[-1];body=(f'var {r} {dest};' if k=='array' else f'if {v}==nil {{return nil,nil}};{r}:=make({dest},len({v}));')
  body+=f'for i:=range {v}{{ item,err:={convert(elem,v+"[i]",decode)};if err!=nil{{return {r},err}};{r}[i]=item }};return {r},nil'
 else:
  key,val=p[1:];body=f'if {v}==nil {{return nil,nil}};'
  if decode:
   body+=f'{r}:=make({dest},len({v}));for _,pair:=range {v}{{ k,err:={convert(key,"pair.Key",True)};if err!=nil{{return nil,err}};value,err:={convert(val,"pair.Value",True)};if err!=nil{{return nil,err}};if _,exists:={r}[k];exists{{return nil,fmt.Errorf("duplicate checkpoint map key")}};{r}[k]=value }};return {r},nil'
  else:
   body+=f'{r}:=make({dest},0,len({v}));for key,value:=range {v}{{ k,err:={convert(key,"key")};if err!=nil{{return nil,err}};val,err:={convert(val,"value")};if err!=nil{{return nil,err}};{r}=append({r},struct{{Key {dt(key)};Value {dt(val)}}}{{k,val}}) }};return {r},nil'
 return f'func({v} {src}) ({dest},error){{{body}}}({x})'

out=['// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.\n// SPDX-License-Identifier: MIT\n\n// Code generated from the reviewed checkpoint field selection; DO NOT EDIT.\npackage model\nimport("github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa";"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointdata";"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc";"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue";"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc";"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce";"encoding/json";"fmt";"time"; "github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"; sfstate "github.com/NVIDIA/vmctl/devices/mlx5/shared/subfunction"; "github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol")\n', '''
type checkpointNode struct { Kind string; Data json.RawMessage }
type checkpointGraph struct { Root int; Nodes []checkpointNode }
type checkpointEncoder struct { nodes []checkpointNode; ids map[any]int; now time.Time; configurationOnly bool; data map[int]checkpointdata.Value; capturedBytes int }
type checkpointDecoder struct { nodes []checkpointNode; values map[int]any }
''']
for n in sorted(used):
 out.append('type checkpoint'+n+' struct {\n'+'\n'.join(f['name'][0].upper()+f['name'][1:]+' '+dt(f['type'])+' `json:"'+f['name']+(',omitempty' if (n,f['name'])==('Model','resourceLimits') else '')+'"`' for f in fields(n))+'\n}\n')
 for decode in [False,True]:
  fn='decode' if decode else 'encode';src='checkpoint'+n if decode else ('*'+n if n in ('meterObject','Model') else n);dst=('*'+n if n in ('meterObject','Model') else n) if decode else 'checkpoint'+n;ctx='checkpointDecoder' if decode else 'checkpointEncoder'
  initial=f'r:=new({n})' if decode and n in ('meterObject','Model') else f'var r {dst}'
  out.append(f'func {fn}{n}(g *{ctx},v {src}) ({dst},error) {{ {initial}; var err error;')
  if not decode and n in ('nicObject','rdmaSend','rdmaQP','pccTXRoute'):
   out.append('if g.configurationOnly {v=configuration'+n+'(v)}')
  for f in fields(n):
   name=f['name'];exported=name[0].upper()+name[1:];rhs='v.'+(exported if decode else name);lhs='r.'+(name if decode else exported)
   if n=='Model' and name=='managedWireQueue' and not decode:rhs='configurationWireQueue(g,'+rhs+')'
   if (n=='rdmaQP' and name=='last' or n=='Model' and name=='started') and not decode:rhs='checkpointTimestamp('+rhs+',g.now)'
   out.append(f'{lhs},err={convert(f["type"],rhs,decode)};if err!=nil{{return r,err}}')
  out.append('return r,nil }')
 encarg='v' if n in ('meterObject','Model') else '*v'
 assign=';'.join('v.'+f['name']+'=value.'+f['name'] for f in fields(n)) if n in ('meterObject','Model') else '*v=value'
 out.append(f'''func save{n}(g *checkpointEncoder,v *{n})(int,error){{
 if v==nil{{return 0,nil}};if id,ok:=g.ids[v];ok{{return id,nil}}
 if len(g.nodes)>=checkpointGraphNodeLimit{{return 0,fmt.Errorf("checkpoint graph exceeds %d nodes",checkpointGraphNodeLimit)}};id:=len(g.nodes)+1;g.ids[v]=id;g.nodes=append(g.nodes,checkpointNode{{Kind:"{n}"}})
 data,err:=encode{n}(g,{encarg});if err!=nil{{return 0,err}};if err:=g.recordData(id,data);err!=nil{{return 0,err}};return id,nil
}}
func load{n}(g *checkpointDecoder,id int)(*{n},error){{
 if id==0{{return nil,nil}};if id<1||id>len(g.nodes)||g.nodes[id-1].Kind!="{n}"{{return nil,fmt.Errorf("invalid {n} checkpoint reference %d",id)}}
 if v,ok:=g.values[id];ok{{typed,ok:=v.(*{n});if !ok{{return nil,fmt.Errorf("checkpoint reference type mismatch")}};return typed,nil}}
 v:=new({n});g.values[id]=v;var data checkpoint{n};if err:=decodeCheckpointJSON(g.nodes[id-1].Data,&data);err!=nil{{return nil,err}}
 value,err:=decode{n}(g,data);if err!=nil{{return nil,err}};{assign};return v,nil
}}
''')
out.append('func applyCheckpointModel(dst,src *Model) {\n'+''.join('dst.'+n+'=src.'+n+'\n' for n in selection['Model'])+'}\n')
path=base/'checkpoint_codec.go';path.write_text('\n'.join(out))
subprocess.run(['gofmt','-w',str(path)],check=True)
subprocess.run(['gofmt','-w',str(path)],check=True)
# Fail regeneration when a model field has no reviewed persistence decision.
omitted=json.loads((base/'checkpoint_omitted.json').read_text())
for n in sorted(used):
 actual={f['name'] for f in T[n]['fields']}
 selected=set(selection[n]);excluded=set(omitted[n])
 if selected & excluded or selected | excluded != actual:
  raise ValueError(('unreviewed checkpoint fields',n,actual-(selected|excluded),(selected|excluded)-actual))
# Reflection checks the real Go structs during ordinary tests as well, so a
# source edit cannot silently omit guest state by skipping regeneration.
audit='''// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Code generated by tools/checkpointgen/generate.py; DO NOT EDIT.
package model
import("reflect")
func checkpointFieldTypes()map[string]reflect.Type{return map[string]reflect.Type{
'''+''.join('"'+n+'":reflect.TypeOf('+n+'{}),\n' for n in sorted(used))+'}}\n'
p=base/'checkpoint_schema_types_test.go';p.write_text(audit)
subprocess.run(['gofmt','-w',str(p)],check=True)

# Check the emitted checkpoint representation independently of live-field selection.
pure='// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.\n// SPDX-License-Identifier: MIT\n// Code generated by tools/checkpointgen/generate.py; DO NOT EDIT.\npackage model\nimport("reflect";"testing";"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointdata")\nfunc TestCheckpointDataTypesArePure(t *testing.T){for _,typ:=range []reflect.Type{'+''.join('reflect.TypeFor[checkpoint'+n+'](),\n' for n in sorted(used))+'}{if err:=checkpointdata.CheckType(typ);err!=nil{t.Error(err)}}}\n'
p=base/'checkpoint_data_types_test.go';p.write_text(pure)
subprocess.run(['gofmt','-w',str(p)],check=True)
