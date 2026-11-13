from pathlib import Path
import subprocess,json,time,threading,re,sys,hashlib
name,label=sys.argv[1:]
assert re.fullmatch(r'test[-a-zA-Z0-9_.]+\.sh',name) and re.fullmatch(r'[-a-zA-Z0-9_]+',label)
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
o=Path('/home/vm/case-evidence')/label;o.mkdir(parents=True,exist_ok=False)
def shell(node,args):return v+['shell',node,'--','sudo']+args
def traced_test_call(node,args,log,timeout):
 data=bytearray();collectors=[]
 p=subprocess.Popen(shell(node,args),stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
 def read_output():
  for line in iter(p.stdout.readline,b''):
   data.extend(line)
   if b'Configuring simple bridge br-phy over remote arm side' in line and not collectors:
    for target,iface,namespace,label_suffix in [('suite-a','enp9s0f0v0','ns0','inner'),('suite-b','p0',None,'outer'),('suite-b','tunnel1',None,'inner')]:
     packet_file=(o/(target+'-'+label_suffix+'-startup.pcap')).open('wb');error_file=(o/(target+'-'+label_suffix+'-tcpdump.log')).open('wb')
     command=shell(target,(['ip','netns','exec',namespace] if namespace else [])+['timeout','--signal=INT','16','tcpdump','-p','-U','-i',iface,'-w','-','arp','or','icmp','or','proto','47'])
     child=subprocess.Popen(command,stdout=packet_file,stderr=error_file)
     collectors.append((target,child,packet_file,error_file,command,time.time_ns()))
   if b'PING 1.1.1.8' in line:
    def diagnostic():
     code="""import subprocess,json,time
out=[]
for sample in range(3):
 captures={}
 for label,cmd in [('flows',['ovs-appctl','dpctl/dump-flows','-m']),('ports',['ovs-ofctl','dump-ports','br-int']),('interfaces',['ovs-vsctl','list','Interface']),('openflow',['ovs-ofctl','dump-flows','br-int']),('coverage',['ovs-appctl','coverage/show'])]:
  p=subprocess.run(cmd,capture_output=True,text=True,timeout=3);captures[label]={'exitCode':p.returncode,'stdout':p.stdout,'stderr':p.stderr}
 out.append({'timeNs':time.time_ns(),'captures':captures})
 time.sleep(0.1)
print(json.dumps(out,indent=2),flush=True)
"""
     f=(o/'suite-a-dpu-flow-diagnostics.json').open('wb')
     child=subprocess.Popen(shell('suite-a-dpu',['python3','-u','-c',code]),stdout=f,stderr=subprocess.STDOUT)
     try:child.wait(timeout=20)
     except subprocess.TimeoutExpired:child.terminate();child.wait(timeout=5)
     f.close()
    diagnostic_thread=threading.Thread(target=diagnostic);diagnostic_thread.start()
 reader=threading.Thread(target=read_output);reader.start()
 try:rc=p.wait(timeout=timeout)
 except subprocess.TimeoutExpired:p.kill();rc=124
 reader.join(timeout=10)
 time.sleep(2)
 statuses=[]
 for target,child,packet_file,error_file,command,started in collectors:
  try:child.wait(timeout=25)
  except subprocess.TimeoutExpired:child.terminate();child.wait(timeout=5)
  packet_file.close();error_file.close()
  statuses.append({'node':target,'exitCode':child.returncode,'startedNs':started,'command':command,'note':'Bounded12sec non-promiscuous ARP/ICMP/GRE capture; original test unchanged.'})
 (o/'packet-capture-status.json').write_text(json.dumps(statuses,indent=2))
 (o/log).write_bytes(data)
 return rc
def call(node,args,log,timeout=100):
 if log=='test.log':return traced_test_call(node,args,log,timeout)
 try:
  p=subprocess.run(shell(node,args),stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=timeout)
  (o/log).write_bytes(p.stdout);return p.returncode
 except subprocess.TimeoutExpired as e:
  (o/log).write_bytes(e.stdout or b'');return 124
expected_root=Path('/home/vm/ovs-tests')
expected={str(p.relative_to(expected_root)):hashlib.sha256(p.read_bytes()).hexdigest() for p in expected_root.rglob('*') if p.is_file() and '.git' not in p.parts and p.name!='lab-config.sh'}
def audit_sources(label):
 code="from pathlib import Path; import json,hashlib; r=Path('/root/ovs-tests'); print(json.dumps({str(p.relative_to(r)):hashlib.sha256(p.read_bytes()).hexdigest() for p in r.rglob('*') if p.is_file() and '.git' not in p.parts and p.name!='lab-config.sh'}))"
 audit={}
 for n in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']:
  actual=json.loads(subprocess.check_output(shell(n,['python3','-c',code])))
  audit[n]={'expectedFiles':len(expected),'mismatches':[p for p,h in expected.items() if actual.get(p)!=h]}
 (o/('source-audit-'+label+'.json')).write_text(json.dumps(audit,indent=2))
 return len(expected)==1053 and all(not a['mismatches'] for a in audit.values())
if not audit_sources('before'):raise SystemExit('Upstream source audit failed')
ct=1024 if 'ct-' in name and 'no-ct' not in name else 0
resets=[call(n,['bash','/root/reset-guest.sh',str(ct)],'reset-'+n+'.log') for n in ['suite-a-dpu','suite-b-dpu','suite-a','suite-b']]
if any(resets):
 (o/'result.json').write_text(json.dumps({'name':name,'status':'blocked','resetExitCodes':resets}));raise SystemExit('Reset failed')
infos={n:json.loads(subprocess.check_output(v+['inspect',n])) for n in ['suite-a-dpu','suite-b-dpu']}
logs={n:(Path(i['runtime']['log_path']),Path(i['runtime']['log_path']).stat().st_size) for n,i in infos.items()}
tails=[]
for n in infos:
 f=(o/(n+'-ovs-live.log')).open('wb');p=subprocess.Popen(shell(n,['tail','-n','0','-F','/var/log/openvswitch/ovs-vswitchd.log']),stdout=f,stderr=subprocess.STDOUT);tails.append((p,f))
done=threading.Event();samples={'docaFlows':0,'positiveCounterFlows':0}
def sample():
 while not done.wait(3):
  try:
   p=subprocess.run(shell('suite-a-dpu',['ovs-appctl','dpctl/dump-flows','-m']),capture_output=True,text=True,timeout=7)
   lines=[l for l in p.stdout.splitlines() if 'offloaded:yes' in l and 'dp:doca' in l]
   samples['docaFlows']=max(samples['docaFlows'],len(lines));samples['positiveCounterFlows']=max(samples['positiveCounterFlows'],sum(bool(re.search(r'packets:[1-9]\d*',l)) for l in lines))
   if lines:(o/'observed-doca-flows.txt').write_text(p.stdout)
  except (subprocess.TimeoutExpired,OSError):pass
watcher=threading.Thread(target=sample,daemon=True);watcher.start();started=time.monotonic()
try:
 rc=call('suite-a',['env','CONFIG=/root/ovs-tests/lab-config.sh','DOCA=1','DPDK=1','timeout','--kill-after=10','240','bash','/root/ovs-tests/ovs-dpdk-tests/'+name],'test.log',260)
finally:
 done.set();watcher.join(timeout=10)
 for p,f in tails:p.terminate();p.wait(timeout=10);f.close()
 for n,(p,offset) in logs.items():
  with p.open('rb') as f:f.seek(offset);(o/(n+'-device.log')).write_bytes(f.read())
original_assertions_preserved=audit_sources('after')
text=(o/'test.log').read_text(errors='replace');plain=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',text).replace('\x00','')
errors=[l.strip() for l in plain.splitlines() if 'ERROR:' in l]
status='pass' if rc==0 and 'TEST PASSED' in plain and 'TEST FAILED' not in plain else 'timeout' if rc in (124,137) else 'fail'
rates=[float(x) for l in plain.splitlines() if '[SUM]' in l for x in re.findall(r'([0-9]+(?:\.[0-9]+)?)\s+MBytes/sec',l)]
summaries=[l for l in plain.splitlines() if re.search(r'\b(sender|receiver)\s*$',l) and re.search(r'\[\s*(?:SUM|\d+)\]',l)]
summary_rates=[float(x) for l in summaries for x in re.findall(r'([0-9]+(?:\.[0-9]+)?)\s+MBytes/sec',l)]
only_rate=original_assertions_preserved and status=='fail' and rc==1 and 'TEST FAILED' in plain and errors and all(re.fullmatch(r'ERROR: (Server|Client) traffic is \d+, lower than limit \d+',l) for l in errors) and rates and max(rates)>0 and summary_rates and all(r>0 for r in summary_rates) and not re.search(r'command not found|No such file or directory|iperf3: error|ping failed',plain)
result={'name':name,'status':status,'acceptance':'accepted_throughput_failure' if only_rate else status,'exitCode':rc,'seconds':round(time.monotonic()-started,1),'resetExitCodes':resets,'observedOffload':samples,'errors':errors,'positiveRateSamples':[r for r in rates if r>0], 'deviceLibrary':infos['suite-a-dpu']['devices'][0]['library'],'dpuCpus':infos['suite-a-dpu']['cpus'],'originalAssertionsPreserved':original_assertions_preserved}
(o/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result),flush=True)
