from pathlib import Path
import subprocess,json,time
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
o=Path('/home/vm/readd-before');o.mkdir(exist_ok=True)
def shell(node,args):return v+['shell',node,'--','sudo']+args
def call(node,args,name,timeout=100):
 with (o/name).open('w') as f:p=subprocess.run(shell(node,args),stdout=f,stderr=subprocess.STDOUT,timeout=timeout)
 return p.returncode
call('suite-a',['rm','-f','/root/pause-matrix-next','/root/matrix-paused'],'unpause.log')
for node in ['suite-a-dpu','suite-b-dpu','suite-a','suite-b']:
 rc=call(node,['bash','/root/reset-guest.sh','1024'],'reset-'+node+'.log');assert rc==0,(node,rc)
logs={};tails=[]
for node in ['suite-a-dpu','suite-b-dpu']:
 info=json.loads(subprocess.check_output(v+['inspect',node]));p=Path(info['runtime']['log_path']);logs[node]=(p,p.stat().st_size)
 f=(o/(node+'-ovs-live.log')).open('w');proc=subprocess.Popen(shell(node,['tail','-n','0','-F','/var/log/openvswitch/ovs-vswitchd.log']),stdout=f,stderr=subprocess.STDOUT);tails.append((proc,f))
try:
 rc=call('suite-a',['env','CONFIG=/root/ovs-tests/lab-config.sh','DOCA=1','DPDK=1','timeout','180','bash','/root/ovs-tests/ovs-dpdk-tests/test-ovs-dpdk-ct-tcp.sh'],'test.log',205)
 time.sleep(2)
 (o/'result.json').write_text(json.dumps({'exitCode':rc,'deviceDigest':'sha256:748d2fe1da1160a958e0b97b763458fe5143675451af7f3805add7cc9c489377'},indent=2))
finally:
 for p,f in tails:p.terminate();p.wait(timeout=10);f.close()
 for node,(p,offset) in logs.items():
  with p.open('rb') as f:f.seek(offset);(o/(node+'-device.log')).write_bytes(f.read())
 for node in ['suite-a-dpu','suite-b-dpu']:call(node,['dmesg'],node+'-dmesg.log')
print('TARGET_COMPLETE',o,flush=True)
