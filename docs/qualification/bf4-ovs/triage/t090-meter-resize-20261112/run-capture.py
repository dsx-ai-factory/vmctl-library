# SPDX-License-Identifier: MIT
"""Run the original case with passive captures on both wire ends and hosts."""
from pathlib import Path
import subprocess,json,time,signal
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];label='t090-capture';c=Path('/home/vm/t090-packet-capture');c.mkdir(exist_ok=False)
procs=[];hosts={}
try:
 for n in ['suite-a','suite-b']:
  path='/tmp/'+label+'.pcap';log='/tmp/'+label+'-tcpdump.log'
  code="import subprocess,json; f=open("+repr(log)+",'wb'); p=subprocess.Popen(['tcpdump','-U','-nn','-i','any','-s','128','-w',"+repr(path)+",'tcp port 5201'],stdout=f,stderr=f,start_new_session=True); print(json.dumps({'pid':p.pid,'path':"+repr(path)+",'log':"+repr(log)+"}))"
  hosts[n]=json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code]))
 for n in ['suite-a-dpu','suite-b-dpu']:
  d=json.loads(subprocess.check_output(v+['inspect',n]));
  for slot in [16,17]:
   a=next(x for x in d['runtime']['nics'] if x['slot']==slot);f=(c/(n+'-pf'+str(slot-16)+'.log')).open('wb')
   cmd=['sudo','-n','nsenter','-t',str(a['namespace_pid']),'-n','tcpdump','-U','-nn','-i',a['tap'],'-s','128','-w',str(c/(n+'-pf'+str(slot-16)+'.pcap')),'tcp port 5201']
   p=subprocess.Popen(cmd,stdout=f,stderr=f,start_new_session=True);procs.append((p,f))
 (c/'capture-start.json').write_text(json.dumps({'hosts':hosts,'wire_processes':[p.pid for p,f in procs]},indent=2)+'\n')
 time.sleep(1)
 assert all(p.poll() is None for p,f in procs)
 r=subprocess.run(['python3','/home/vm/run-control-case.py','test-ovs-dpdk-meter-resize-tcp-2-switches.sh',label]);assert r.returncode==0
finally:
 for p,f in procs:
  if p.poll() is None:subprocess.run(['sudo','-n','kill','-INT','--','-'+str(p.pid)],check=True)
  p.wait(timeout=15);f.close()
 for n,d in hosts.items():
  code="import os,signal,time; from pathlib import Path; p="+str(d['pid'])+"; cmd=Path('/proc/'+str(p)+'/cmdline').read_bytes(); assert b'tcpdump' in cmd and "+repr(d['path'].encode())+" in cmd; os.kill(p,signal.SIGINT); time.sleep(1)"
  subprocess.run(v+['shell',n,'--','sudo','python3','-c',code],check=True)
  for key in ['path','log']:
   raw=subprocess.check_output(v+['shell',n,'--','sudo','cat',d[key]]);(c/(n+('.pcap' if key=='path' else '.log'))).write_bytes(raw)
print('Captures preserved at '+str(c))
