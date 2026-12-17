# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import ctypes as c,json,pathlib,tempfile,sys
root=pathlib.Path(sys.argv[2])
name=sys.argv[1]
lib=c.CDLL(str(root/(name+'.so')))
u64,u32,u16=c.c_uint64,c.c_uint32,c.c_uint16
buf=c.c_void_p
DMA=c.CFUNCTYPE(u32,u64,u64,buf,u32,u32)
NOTIFY=c.CFUNCTYPE(None,u64)
@DMA
def dma(opaque,address,pointer,length,write):
 if not write: c.memset(pointer,0,length)
 return 0
@NOTIFY
def notify(opaque): pass
for symbol,args,ret in [
 ('VMDeviceOpenEvents',[c.c_char_p,DMA,NOTIFY,u64,buf,u32],u64),
 ('VMDeviceOpenFrozen',[c.c_char_p,DMA,NOTIFY,u64,buf,u32],u64),
 ('VMDeviceOpenVFEvents',[u64,u16,DMA,NOTIFY,u64,buf,u32],u64),
 ('VMDeviceOpenVFFrozen',[u64,u16,DMA,NOTIFY,u64,buf,u32],u64),
 ('VMDeviceCheckpoint',[u64,u32,buf,c.POINTER(u32),buf,u32],u32),
 ('VMDeviceReadPCIVendor',[u64,u64,u32],u64),
 ('VMDeviceWritePCIVendor',[u64,u64,u64,u32],None),
 ('VMDeviceReady',[u64],u32),('VMDeviceVFCapacity',[u64],u16),('VMDeviceClose',[u64],None)]:
 f=getattr(lib,symbol);f.argtypes=args;f.restype=ret
message=c.create_string_buffer(4096)
def checkpoint(handle,action,data=None):
 length=u32(len(data) if data is not None else 0)
 memory=c.create_string_buffer(data) if data is not None else None
 code=lib.VMDeviceCheckpoint(handle,action,memory,c.byref(length),message,len(message))
 assert not code,(action,message.value)
 if action==1:
  memory=c.create_string_buffer(length.value)
  code=lib.VMDeviceCheckpoint(handle,2,memory,c.byref(length),message,len(message))
  assert not code,message.value
  return memory.raw[:length.value]
ports=json.loads((root/(name+'.json')).read_text())['ports']
for port,descriptor in ports.items():
 with tempfile.TemporaryDirectory() as temp:
  directory=pathlib.Path(temp)
  config={'port':port,'peers':[],'interface':descriptor,'filesystem':str(directory/'files'),'parameters':{}}
  if name=='bf4':config['parameters']={'num_vfs':'2'}
  else:config['parameters']={'planes':'4','management':'ecpf'}
  (directory/'files').mkdir(mode=0o700)
  path=directory/'launch.json';path.write_text(json.dumps(config));path.chmod(0o600)
  handles=[]
  def opened(frozen):
   fn=lib.VMDeviceOpenFrozen if frozen else lib.VMDeviceOpenEvents
   h=fn(str(path).encode(),dma,notify,0,message,len(message));assert h,message.value
   handles.append(h);return h
  try:
   source=opened(False)
   assert lib.VMDeviceReady(source)==1
   lib.VMDeviceWritePCIVendor(source,12,123,4)
   checkpoint(source,0);saved=checkpoint(source,1)
   checkpoint(source,4)
   assert lib.VMDeviceReadPCIVendor(source,12,4)==123
   target=opened(True)
   checkpoint(target,3,saved)
   checkpoint(target,4)
   assert lib.VMDeviceReadPCIVendor(target,12,4)==123,(port,'VSC lost')
   assert lib.VMDeviceReady(target)==1
   checkpoint(target,0);checkpoint(target,1);checkpoint(target,4)
   if name=='bf4' and port.startswith('host'):
    assert lib.VMDeviceVFCapacity(source)==2
    # Seed a valid enabled-VF checkpoint as if the PF driver had enabled VF0.
    seeded=json.loads(saved)
    graph=seeded['model']['Model']['Graph']
    graph['Nodes'][graph['Root']-1]['Data']['vfEnabled'][0]=True
    vfparent=opened(True)
    checkpoint(vfparent,3,json.dumps(seeded).encode())
    checkpoint(vfparent,4)
    vf=lib.VMDeviceOpenVFEvents(vfparent,0,dma,notify,0,message,len(message));assert vf,message.value
    handles.append(vf)
    checkpoint(vf,0);vf_saved=checkpoint(vf,1);checkpoint(vf,4)
    assert 'Model' in json.loads(vf_saved)['model'], 'VF bypassed configuration adapter'
    restored_parent=opened(True)
    checkpoint(restored_parent,3,json.dumps(seeded).encode())
    restored_vf=lib.VMDeviceOpenVFFrozen(restored_parent,0,dma,notify,0,message,len(message));assert restored_vf,message.value
    handles.append(restored_vf)
    # Restore follows the production PF-before-VF path using the frozen factory.
    assert lib.VMDeviceReady(restored_vf)==0
    checkpoint(restored_vf,3,vf_saved)
    checkpoint(restored_parent,4);checkpoint(restored_vf,4)
    checkpoint(restored_vf,0);checkpoint(restored_vf,1);checkpoint(restored_vf,4)
   print(name,port,'native checkpoint lifecycle passed',flush=True)
  finally:
   for h in reversed(handles):lib.VMDeviceClose(h)
