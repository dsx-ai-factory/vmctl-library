from pathlib import Path
import subprocess,json,time,threading,re,sys,hashlib
name,label=sys.argv[1:]
assert re.fullmatch(r'test[-a-zA-Z0-9_.]+\.sh',name) and re.fullmatch(r'[-a-zA-Z0-9_]+',label)
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
o=Path('/home/vm/case-evidence')/label;o.mkdir(parents=True,exist_ok=False)
def shell(node,args):return v+['shell',node,'--','sudo']+args
def call(node,args,log,timeout=100):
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
collectors=[]
capture_ready=[]
watch_code="import os,sys,time,subprocess\nend=time.monotonic()+90\nwhile time.monotonic()<end:\n p=subprocess.run(['ip','netns','exec','ns0','ip','link','show','dev','enp9s0f0v0'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)\n if p.returncode==0:\n  print('CAPTURE_START_NS='+str(time.time_ns()),file=sys.stderr,flush=True)\n  os.execvp('ip',['ip','netns','exec','ns0','timeout','--signal=INT','40','tcpdump','-p','-U','-nn','-i','enp9s0f0v0','-w','-','arp','or','icmp'])\n time.sleep(.02)\nraise SystemExit('Namespace/VF capture readiness timed out')\n"
def capture_stderr(node,stream,path):
 with path.open('wb') as f:
  for line in iter(stream.readline,b''):
   f.write(line);f.flush()
   if b'listening on' in line:capture_ready.append({'node':node,'listening_seen_ns':time.time_ns()})
for node in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']:
 f=(o/(node+'-startup.pcap')).open('wb')
 code=watch_code
 if node.endswith('-dpu'):
  code=code.replace("import os,sys,time,subprocess", "import os,sys,time,subprocess,json").replace("if p.returncode==0:", "if p.returncode==0 and 'UP' in json.loads(subprocess.check_output(['ip','-j','link','show','dev','br-phy']))[0]['flags']:")
  code=code.replace("['ip','netns','exec','ns0','ip','link','show','dev','enp9s0f0v0']","['ip','link','show','dev','br-phy']").replace("os.execvp('ip',['ip','netns','exec','ns0','timeout'","os.execvp('timeout',['timeout'").replace("'enp9s0f0v0','-w','-','arp','or','icmp'","'br-phy','-w','-','arp','or','ip6'")
 child=subprocess.Popen(shell(node,['python3','-u','-c',code]),stdout=f,stderr=subprocess.PIPE)
 t=threading.Thread(target=capture_stderr,args=(node,child.stderr,o/(node+'-capture.log')),daemon=True);t.start()
 collectors.append((node,child,f,t))
done=threading.Event();samples={'docaFlows':0,'positiveCounterFlows':0}
def sample():
 while not done.wait(.5):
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
capture_status=[]
for node,child,f,t in collectors:
 try:child.wait(timeout=45)
 except subprocess.TimeoutExpired:child.terminate();child.wait(timeout=5)
 f.close();t.join(timeout=5)
 capture_status.append({'node':node,'exit_code':child.returncode})
(o/'capture-status.json').write_text(json.dumps({'collectors':capture_status,'readiness':capture_ready,'note':'Original upstream source/assertions unchanged; VF and DPU br-phy watchers start after reset before original script. Read-only non-promiscuous capture. Diagnostic run excluded from qualification score.'},indent=2)+'\n')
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
