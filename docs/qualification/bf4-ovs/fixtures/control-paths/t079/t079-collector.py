from pathlib import Path
import json,subprocess,sys,time
out=Path(sys.argv[1]);out.mkdir(parents=True,exist_ok=False)
mods=['dpdk','netdev_doca','netdev_doca_ext','ovs_doca','netdev_offload','netdev_offload_dpdk','netdev_offload_doca','netdev_offload_ext','dpdk_offload_doca','dpif_doca','netdev_offload_tc']
stop=time.monotonic()+180;lastdebug=0;lastports=0
for name,cmd in [('devlink.json',['devlink','-j','port','show']),('links.json',['ip','-j','-d','link','show']),('rdma.json',['rdma','-j','link','show']),('kernel-before.log',['dmesg','-T'])]:
 p=subprocess.run(cmd,capture_output=True,text=True,timeout=10);(out/name).write_text(p.stdout+p.stderr)
with (out/'samples.jsonl').open('w') as f:
 while time.monotonic()<stop and not (out/'STOP').exists():
  cmds=[['ovs-appctl','--timeout=1','dpctl/dump-flows','-m'],['ovs-appctl','--timeout=1','dpctl/dump-flows','-m','type=partially-offloaded']]
  now=time.monotonic()
  if now-lastdebug>1:
   cmds.insert(0,['ovs-appctl','--timeout=1','vlog/set']+[m+':file:DBG' for m in mods]);lastdebug=now
  if now-lastports>1:
   cmds += [['ovs-vsctl','--timeout=1','--columns=name,type,ofport,options,error','list','Interface'],['ovs-appctl','--timeout=1','dpif/show']];lastports=now
  for cmd in cmds:
   try:
    p=subprocess.run(cmd,capture_output=True,text=True,timeout=2);record={'time_ns':time.time_ns(),'cmd':cmd,'rc':p.returncode,'stdout':p.stdout,'stderr':p.stderr}
   except subprocess.TimeoutExpired:record={'time_ns':time.time_ns(),'cmd':cmd,'timeout':True}
   f.write(json.dumps(record)+'\n');f.flush()
  time.sleep(.10)
subprocess.run(['ovs-appctl','--timeout=2','vlog/set']+[m+':file:INFO' for m in mods],capture_output=True,timeout=3)

p=subprocess.run(['dmesg','-T'],capture_output=True,text=True,timeout=10);(out/'kernel-after.log').write_text(p.stdout+p.stderr)
