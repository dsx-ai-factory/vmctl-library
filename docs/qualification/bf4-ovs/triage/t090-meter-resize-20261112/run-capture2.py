# SPDX-License-Identifier: MIT
"""Passive captures started after original setup; no workload or provider changes."""
from pathlib import Path
import subprocess,json,time
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];label='t090-capture2';c=Path('/home/vm/t090-packet-capture2');c.mkdir(exist_ok=False);procs=[];hosts={}
try:
 for n in ['suite-a-dpu','suite-b-dpu']:
  d=json.loads(subprocess.check_output(v+['inspect',n]))
  for slot in [16,17]:
   a=next(x for x in d['runtime']['nics'] if x['slot']==slot);f=(c/(n+'-pf'+str(slot-16)+'.log')).open('wb')
   p=subprocess.Popen(['sudo','-n','nsenter','-t',str(a['namespace_pid']),'-n','tcpdump','-U','-nn','-i',a['tap'],'-s','128','-w',str(c/(n+'-pf'+str(slot-16)+'.pcap')),'tcp port 5201'],stdout=f,stderr=f,start_new_session=True);procs.append((p,f))
 r=subprocess.Popen(['python3','/home/vm/run-control-case.py','test-ovs-dpdk-meter-resize-tcp-2-switches.sh',label]);deadline=time.monotonic()+300
 while r.poll() is None and time.monotonic()<deadline:
  p=subprocess.run(v+['shell','suite-a-dpu','--','sudo','ovs-ofctl','-O','OpenFlow13','meter-stats','br-phy-2'],capture_output=True,timeout=10)
  if b'meter:2 ' in p.stdout:break
  time.sleep(1)
 assert r.poll() is None,'Test finished before capture start'
 for n,ns in [('suite-a','ns0'),('suite-a','ns1'),('suite-b','')]:
  key=n+('-'+ns if ns else '');path='/tmp/'+label+'-'+key+'.pcap';log=path+'.log';cmd=(['ip','netns','exec',ns] if ns else [])+['tcpdump','-U','-nn','-i','any','-s','128','-w',path,'tcp port 5201']
  code='import subprocess,json; f=open('+repr(log)+",'wb');p=subprocess.Popen("+repr(cmd)+",stdout=f,stderr=f,start_new_session=True);print(json.dumps({'pid':p.pid,'path':"+repr(path)+",'log':"+repr(log)+"}))"
  hosts[key]={'node':n,**json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code]))}
 (c/'capture-start.json').write_text(json.dumps(hosts,indent=2)+'\n');assert r.wait(timeout=950)==0
finally:
 for p,f in procs:
  if p.poll() is None:subprocess.run(['sudo','-n','kill','-INT','--','-'+str(p.pid)],check=True)
  p.wait(timeout=15);f.close()
 for key,d in hosts.items():
  code="import os,signal,time;from pathlib import Path;p="+str(d['pid'])+";f=Path('/proc/'+str(p)+'/cmdline');cmd=f.read_bytes() if f.exists() else b'';assert not cmd or (b'tcpdump' in cmd and "+repr(d['path'].encode())+" in cmd);os.kill(p,signal.SIGINT) if cmd else None;time.sleep(1);print('signalled' if cmd else 'already stopped by suite cleanup')"
  p=subprocess.run(v+['shell',d['node'],'--','sudo','python3','-c',code],capture_output=True,check=True);(c/(key+'-stop.log')).write_bytes(p.stdout+p.stderr)
  for field,ext in [('path','.pcap'),('log','.log')]:
   (c/(key+ext)).write_bytes(subprocess.check_output(v+['shell',d['node'],'--','sudo','cat',d[field]]))
print('Captures preserved at '+str(c))
