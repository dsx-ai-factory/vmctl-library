# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Generate explicit package-local codecs joined through checkpointgraph."""
import json,pathlib,subprocess
BASE=pathlib.Path(__file__).resolve().parents[3]
PARSER=pathlib.Path(__file__).with_name('types.go')
ROOTS={'dpa':['Processes','Thread','ControlChannel','PCCEvents','PCCProbes','PCCFlowTags','PCCSlots','PCCCreate','PCCEvent'], 'pcc':['Transport'], 'queue':['CopyQueue','SendQueue','ReceiveQueue']}
REGISTRY={}
HEADER='// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.\n// SPDX-License-Identifier: MIT\n'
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

def cap(s):return s[0].upper()+s[1:]

for pkg,roots in ROOTS.items():
 folder=BASE/pkg;types=json.loads(subprocess.check_output(['go','run',str(PARSER),str(folder)]))
 # The initial review enumerates every reached field. Later regeneration reads
 # those decisions and fails if a new field has not been classified explicitly.
 field_file=folder/'checkpoint_fields.json';omitted_file=folder/'checkpoint_omitted.json'
 selected=json.loads(field_file.read_text()) if field_file.exists() else {}
 omitted=json.loads(omitted_file.read_text()) if omitted_file.exists() else {}
 used=set();serial=0
 def visit(n):
  if n in used:return
  used.add(n)
  if n not in selected:
   selected[n]=[];omitted[n]={}
   for f in types[n]['fields']:
    name,t=f['name'],f['type']
    if t.startswith(('sync.', 'processMutex')):
     omitted[n][name]='Fresh process-local lock; execution is quiescent during graph encoding'
    elif pkg=='queue' and t.startswith('func('):
     omitted[n][name]='Rebound to fresh owning model callbacks before restored execution'
    elif name=='checkpointUnbound' and n=='Processes':
     omitted[n][name]='Runtime guard: restored execution stays blocked until callbacks are rebound'
    else:selected[n].append(name)
  for f in fields(n):dt(f['type'])
 def fields(n):
  actual={f['name']:f for f in types[n]['fields']}
  return [actual[k] for k in selected[n]]
 def dto(n):return 'Checkpoint'+cap(n)
 def dt(t):
  if pkg=='dpa' and t in ('Outbox','HostWindow'):return 'int'
  if t in ('func() uint64','func(PCCProbePriority) error'):return 'bool'
  if t=='error':return '*CheckpointFault'
  if t in REGISTRY:return REGISTRY[t]['dto']
  p=split(t);k=p[0]
  if k=='ptr':
   if p[1] in types and 'fields' in types[p[1]]:visit(p[1]);return 'int'
   if p[1] in REGISTRY:return 'int'
   return '*'+dt(p[1])
  if k=='slice':return '[]'+dt(p[1])
  if k=='array':return '['+p[1]+']'+dt(p[2])
  if k=='map':return '[]struct{Key '+dt(p[1])+';Value '+dt(p[2])+'}'
  v=p[1]
  if v in types and 'fields' in types[v]:visit(v);return dto(v)
  if 'func(' in v or v=='any' or '.' in v and v not in ('time.Time','time.Duration','dma.Ring','roce.Packet','dpa.Handle'):
   raise ValueError(('unreviewed foreign type',pkg,v))
  if v in types and types[v]['type'].startswith('interface'):raise ValueError(('unreviewed interface',pkg,v))
  return v
 def convert(t,x,decode=False):
  global serial
  if pkg=='dpa' and t in ('Outbox','HostWindow'):
   return ('decodeCheckpoint'+t+'(g,'+x+')') if decode else 'g.SaveCapability("dpa.'+t+'",'+x+')'
  if t=='func() uint64':return 'checkpointClockMarker('+x+')' if decode else 'func()(bool,error){return '+x+'!=nil,nil}()'
  if t=='func(PCCProbePriority) error':return 'checkpointPriorityMarker('+x+')' if decode else 'func()(bool,error){return '+x+'!=nil,nil}()'
  if t=='error':return ('decode' if decode else 'encode')+'CheckpointFault('+x+',0)'
  if t in REGISTRY:
   r=REGISTRY[t];return r['decode' if decode else 'encode']+'(g,'+x+')'
  p=split(t);k=p[0];dest=t if decode else dt(t);source=dt(t) if decode else t
  if k=='named':
   if p[1] in used:return ('Decode' if decode else 'Encode')+'Checkpoint'+cap(p[1])+'(g,'+x+')'
   if t=='time.Time' and not decode:return 'func()(time.Time,error){return checkpointgraph.Timestamp('+x+',g.TimeBase()),nil}()'
   return 'func()('+dest+',error){return '+x+',nil}()'
  if k=='ptr':
   if p[1] in used:return ('Load' if decode else 'Save')+'Checkpoint'+cap(p[1])+'(g,'+x+')'
   if p[1] in REGISTRY:return REGISTRY[p[1]]['load' if decode else 'save']+'(g,'+x+')'
  serial+=1;i=str(serial);v='v'+i;r='r'+i
  if k=='ptr':body='if '+v+'==nil{return nil,nil};item,err:='+convert(p[1],'*'+v,decode)+';if err!=nil{return nil,err};return &item,nil'
  elif k in ('array','slice'):
   body=('var '+r+' '+dest+';' if k=='array' else 'if '+v+'==nil{return nil,nil};'+r+':=make('+dest+',len('+v+'));')
   body+='for i:=range '+v+'{item,err:='+convert(p[-1],v+'[i]',decode)+';if err!=nil{return '+r+',err};'+r+'[i]=item};return '+r+',nil'
  else:
   key,value=p[1:];body='if '+v+'==nil{return nil,nil};'
   if decode:
    body+=r+':=make('+dest+',len('+v+'));for _,pair:=range '+v+'{key,err:='+convert(key,'pair.Key',True)+';if err!=nil{return nil,err};value,err:='+convert(value,'pair.Value',True)+';if err!=nil{return nil,err};if _,exists:='+r+'[key];exists{return nil,fmt.Errorf("duplicate checkpoint map key")};'+r+'[key]=value};return '+r+',nil'
   else:
    body+=r+':=make('+dest+',0,len('+v+'));for key,value:=range '+v+'{k,err:='+convert(key,'key')+';if err!=nil{return nil,err};val,err:='+convert(value,'value')+';if err!=nil{return nil,err};'+r+'=append('+r+',struct{Key '+dt(key)+';Value '+dt(value)+'}{k,val})};return '+r+',nil'
  return 'func('+v+' '+source+')('+dest+',error){'+body+'}('+x+')'
 for n in roots:visit(n)
 extras={'dpa':'', 'pcc':'"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa";"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce";', 'queue':'"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma";'}[pkg]
 needs_time=any(f['type'].startswith('time.') for n in used for f in fields(n))
 out=[HEADER+'// Code generated from reviewed checkpoint field selections; DO NOT EDIT.\npackage '+pkg+'\nimport("encoding/json";'+('"fmt";' if any(f["type"].startswith("map[") for n in used for f in fields(n)) else '')+('"time";' if needs_time else '')+'"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointgraph";"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson";'+extras+')']
 for n in sorted(used):
  out.append('type '+dto(n)+' struct{'+''.join(cap(f['name'])+' '+dt(f['type'])+' `json:"'+f['name']+'"`;\n' for f in fields(n))+'}\n')
  for decode in [False,True]:
   fn=('Decode' if decode else 'Encode')+'Checkpoint'+cap(n);has_lock=any(f['type'].startswith(('sync.', 'processMutex')) for f in types[n]['fields']);ptr=n if not has_lock else '*'+n
   source=dto(n) if decode else ptr;dest=ptr if decode else dto(n);context='Decoder' if decode else 'Encoder'
   out.append('func '+fn+'(g checkpointgraph.'+context+',v '+source+')('+dest+',error){'+('r:=new('+n+');' if decode and has_lock else 'var r '+dest+';')+'var err error;')
   if not decode and pkg=='dpa' and n=='Processes':out.append('v.mu.data.Lock();defer v.mu.data.Unlock();if !v.mu.frozen{return r,fmt.Errorf("DPA checkpoint requires a freeze lease")}')
   if not decode and pkg=='dpa' and n=='PCCProbes':out.append('if g.DiscardNetworkTraffic() {v.pending=make(map[PCCProbeID]pccProbe);v.flows=make(map[uint64]PCCProbeID)}')
   if not decode and pkg=='pcc' and n=='Transport':out.append('if g.DiscardNetworkTraffic() {v.requests=make(map[dpa.PCCProbeID]request)}')
   for f in fields(n):
    name=f['name'];public=cap(name);rhs='v.'+(public if decode else name);lhs='r.'+(name if decode else public)
    out.append(lhs+',err='+convert(f['type'],rhs,decode)+';if err!=nil{return r,err}')
   if decode and n=='Processes':out.append('r.checkpointUnbound=true')
   out.append('return r,nil}')
  expr='v' if has_lock else '*v'
  assign=';'.join('p.'+f['name']+'=value.'+f['name'] for f in fields(n)) if has_lock else '*p=value'
  if n=='Processes':assign+=';p.checkpointUnbound=true'
  out.append('''func SaveCheckpoint%s(g checkpointgraph.Encoder,v *%s)(int,error){
if v==nil{return 0,nil};return g.SaveDataNode("%s.%s",v,func()(any,error){data,err:=EncodeCheckpoint%s(g,%s);if err!=nil{return nil,err};return data,nil})}
func LoadCheckpoint%s(g checkpointgraph.Decoder,id int)(*%s,error){
if id==0{return nil,nil};p:=new(%s);result,err:=g.LoadNode("%s.%s",id,p,func(data json.RawMessage)error{var state %s;if err:=checkpointjson.DecodeBounded(data,&state,checkpointjson.ExpandedLimit);err!=nil{return err};value,err:=DecodeCheckpoint%s(g,state);if err!=nil{return err};%s;return nil});if err!=nil{return nil,err};return result.(*%s),nil}
'''%(cap(n),n,pkg,n,cap(n),expr,cap(n),n,n,pkg,n,dto(n),cap(n),assign,n))
 (folder/'checkpoint_codec.go').write_text('\n'.join(out));subprocess.run(['gofmt','-w',str(folder/'checkpoint_codec.go')],check=True);subprocess.run(['gofmt','-w',str(folder/'checkpoint_codec.go')],check=True)
 for n in sorted(used):
  actual={f['name'] for f in types[n]['fields']};included=set(selected[n]);excluded=set(omitted[n]);assert not included&excluded and included|excluded==actual,(pkg,n,actual-(included|excluded))
  if n[0].isupper():REGISTRY[pkg+'.'+n]={'dto':pkg+'.'+dto(n),'encode':pkg+'.EncodeCheckpoint'+cap(n),'decode':pkg+'.DecodeCheckpoint'+cap(n),'save':pkg+'.SaveCheckpoint'+cap(n),'load':pkg+'.LoadCheckpoint'+cap(n)}
 field_file.write_text(json.dumps(selected,indent=2)+'\n');omitted_file.write_text(json.dumps(omitted,indent=2)+'\n')
 audit=HEADER+'// Code generated by checkpointgen/foreign.py; DO NOT EDIT.\npackage '+pkg+'\nimport "reflect"\nfunc checkpointFieldTypes()map[string]reflect.Type{return map[string]reflect.Type{'+''.join('"'+n+'":reflect.TypeOf('+n+'{}),\n' for n in sorted(used))+'}}\n'
 (folder/'checkpoint_schema_types_test.go').write_text(audit)
 audit=(BASE/'model/checkpoint_schema_test.go').read_text().replace('package model','package '+pkg).replace('TestCheckpointFieldSelectionCoversEveryModelField','TestCheckpointFieldSelectionCoversEveryExecutionField')
 (folder/'checkpoint_schema_test.go').write_text(audit)
 subprocess.run(['gofmt','-w',str(folder/'checkpoint_schema_types_test.go'),str(folder/'checkpoint_schema_test.go')],check=True)
 pure=HEADER+'// Code generated by checkpointgen/foreign.py; DO NOT EDIT.\npackage '+pkg+'\nimport("reflect";"testing";"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointdata")\nfunc TestCheckpointDataTypesArePure(t *testing.T){for _,typ:=range []reflect.Type{'+''.join('reflect.TypeFor['+dto(n)+'](),\n' for n in sorted(used))+'}{if err:=checkpointdata.CheckType(typ);err!=nil{t.Error(err)}}}\n'
 (folder/'checkpoint_data_types_test.go').write_text(pure)
 subprocess.run(['gofmt','-w',str(folder/'checkpoint_data_types_test.go')],check=True)
 print(pkg,len(used),'reviewed structs')
(pathlib.Path(__file__).with_name('foreign_types.json')).write_text(json.dumps(REGISTRY,indent=2)+'\n')
