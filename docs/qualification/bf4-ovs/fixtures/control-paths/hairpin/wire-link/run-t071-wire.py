from pathlib import Path
import subprocess,json,time,threading,re,sys,hashlib,shutil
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
def fixture_snapshot():
 data={};healthy=True
 expected={(0,0):'eth0',(0,1):'eth1',(1,0):'eth2',(1,1):'eth3'}
 for node in ['suite-a-dpu','suite-b-dpu']:
  try:
   info=json.loads(subprocess.check_output(v+['inspect',node],timeout=20))
   p=subprocess.run(shell(node,['devlink','-j','port','show']),capture_output=True,text=True,timeout=20)
   if p.returncode:raise RuntimeError(p.stderr)
   ports=json.loads(p.stdout)['port'];vf={}
   for port in ports.values():
    if port.get('flavour')=='pcivf' and port.get('controller')==1:
     vf[(port['pfnum'],port['vfnum'])]=port.get('netdev')
   log=Path(info['runtime']['log_path'])
   with log.open('rb') as f:f.seek(max(0,log.stat().st_size-4*1024*1024));tail=f.read().decode(errors='replace')
   counts=re.findall(r'\bmkeys=(\d+)',tail)
   exhausted=[line for line in tail.splitlines() if 'resource-reject status=0xf' in line and 'mkeyCommand' in line]
   last=int(counts[-1]) if counts else None
   node_ok=vf==expected and (last is None or last<56)
   data[node]={'vf_representors':{str(k):val for k,val in vf.items()},'expected_representors':{str(k):val for k,val in expected.items()},'last_reported_mkeys':last,'recent_mkey_exhaustion':bool(exhausted),'mkey_exhaustion_samples':exhausted[-3:],'healthy':node_ok,'runtime_boot_id':info['runtime']['boot_id']}
   healthy=healthy and node_ok
  except Exception as exc:data[node]={'healthy':False,'error':str(exc)};healthy=False
 return {'healthy':healthy,'nodes':data,'scope':'Representor set/names and non-invasive native MKey headroom/exhaustion diagnostics. No MR registration or test workload is added.'}

def normalize_representor_names():
 expected={(0,0):'eth0',(0,1):'eth1',(1,0):'eth2',(1,1):'eth3'}
 for node in ['suite-a-dpu','suite-b-dpu']:
  p=subprocess.run(shell(node,['devlink','-j','port','show']),capture_output=True,text=True,timeout=20)
  if p.returncode:continue
  ports=json.loads(p.stdout)['port'];vf={(x['pfnum'],x['vfnum']):x.get('netdev') for x in ports.values() if x.get('flavour')=='pcivf' and x.get('controller')==1}
  if set(vf)!=set(expected) or vf==expected:continue
  mapping=[(vf[key],expected[key]) for key in sorted(expected)]
  code="import subprocess,json,sys; pairs=json.loads(sys.argv[1]); existing={x['ifname'] for x in json.loads(subprocess.check_output(['ip','-j','link','show']))}; assert all(n not in existing or n in {a for a,b in pairs} for a,n in pairs); assert all('ivfrep'+str(i) not in existing for i in range(4));\nfor i,(old,new) in enumerate(pairs):\n subprocess.run(['ip','link','set',old,'down'],check=True);subprocess.run(['ip','link','set',old,'name','ivfrep'+str(i)],check=True)\nfor i,(old,new) in enumerate(pairs):\n subprocess.run(['ip','link','set','ivfrep'+str(i),'name',new],check=True);subprocess.run(['ip','link','set',new,'up'],check=True)\n"
  call(node,['python3','-c',code,json.dumps(mapping)],'representor-names-'+node+'.log')

case_source=(expected_root/'ovs-dpdk-tests'/name).read_text()
ct_requested=bool(re.search(r'(?:^|-)ct(?:-|\.sh$)',name) or 'ovs_add_ct_rules' in case_source or re.search(r'\bct\(',case_source))
ct=1024 if ct_requested and 'no-ct' not in name else 0
resets=[call(n,['bash','/root/reset-guest.sh',str(ct)],'reset-'+n+'.log') for n in ['suite-a-dpu','suite-b-dpu','suite-a','suite-b']]
def wait_fixture_ready():
 for attempt in range(10):
  normalize_representor_names();state=fixture_snapshot()
  if state['healthy']:return state
  time.sleep(.5)
 return state
fixture_before=wait_fixture_ready();fixture_recovery=None
if any(resets) or not fixture_before['healthy']:
 for f in o.glob('reset-*.log'):shutil.copy2(f,o/('initial-'+f.name))
 fixture_recovery=label+'-baseline-'+str(int(time.time()))
 with (o/'baseline-recovery-driver.log').open('wb') as f:
  recovery=subprocess.run(['python3','/home/vm/cold-restart-inventory.py',fixture_recovery],stdout=f,stderr=subprocess.STDOUT,timeout=800)
 shutil.copytree(Path('/home/vm/update-evidence')/fixture_recovery,o/'baseline-recovery')
 if recovery.returncode:raise SystemExit('Cold baseline recovery failed')
 resets=[call(n,['bash','/root/reset-guest.sh',str(ct)],'reset-'+n+'.log') for n in ['suite-a-dpu','suite-b-dpu','suite-a','suite-b']]
 normalize_representor_names()
fixture_ready=wait_fixture_ready()
(o/'fixture-preflight.json').write_text(json.dumps({'before':fixture_before,'ready':fixture_ready,'recovery':fixture_recovery,'reset_exit_codes':resets},indent=2)+'\n')
if any(resets) or not fixture_ready['healthy']:
 (o/'result.json').write_text(json.dumps({'name':name,'status':'blocked','resetExitCodes':resets,'fixturePreflightPassed':False}));raise SystemExit('Fixture baseline not healthy')
packet_dir='/tmp/t079-packets-'+label
packet_collectors=[]
for node in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']:
 f=(o/('packet-collector-'+node+'.log')).open('wb')
 p=subprocess.Popen(shell(node,['python3','/root/bf4-control-fixture/t079-packet-collector.py',packet_dir]),stdout=f,stderr=subprocess.STDOUT)
 packet_collectors.append((node,p,f))
collector_dir='/tmp/t079-diagnostic-'+label
collector_log=(o/'collector-driver.log').open('wb')
collector=subprocess.Popen(shell('suite-a-dpu',['python3','/root/bf4-control-fixture/t079-collector.py',collector_dir]),stdout=collector_log,stderr=subprocess.STDOUT)
infos={n:json.loads(subprocess.check_output(v+['inspect',n])) for n in ['suite-a-dpu','suite-b-dpu']}
wire_captures=[]
for node,info in infos.items():
 for nic in info['runtime']['nics']:
  if nic['slot'] not in [16,17]:continue
  capture_name=node+'-wire-'+str(nic['slot']);f=(o/(capture_name+'.pcap')).open('wb');e=(o/(capture_name+'.log')).open('wb')
  p=subprocess.Popen(['sudo','-n','nsenter','-t',str(nic['namespace_pid']),'-n','timeout','--signal=INT','170','tcpdump','-p','-U','-n','-i',nic['tap'],'-w','-'],stdout=f,stderr=e,start_new_session=True)
  wire_captures.append((capture_name,p,f,e))
(o/'wire-attachments.json').write_text(json.dumps({n:i['runtime']['nics'] for n,i in infos.items()},indent=2)+'\n')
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
assert collector.poll() is None and all(p.poll() is None for _,p,_ in packet_collectors), 'Collector failed to start'
assert name == 'test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh', 'Test filename changed'
watcher=threading.Thread(target=sample,daemon=True);watcher.start();started=time.monotonic()
try:
 rc=call('suite-a',['env','BASH_ENV=/root/bf4-control-fixture/control-fixture.sh','CONFIG=/root/ovs-tests/lab-config.sh','DOCA=1','DPDK=1','timeout','--kill-after=10','900','bash','/root/ovs-tests/ovs-dpdk-tests/'+name],'test.log',920)
finally:
 done.set();watcher.join(timeout=10)
 for p,f in tails:p.terminate();p.wait(timeout=10);f.close()
 for n,(p,offset) in logs.items():
  with p.open('rb') as f:f.seek(offset);(o/(n+'-device.log')).write_bytes(f.read())
call('suite-a-dpu',['touch',collector_dir+'/STOP'],'collector-stop.log')
collector.wait(timeout=20);collector_log.close()
subprocess.run(v+['cp','suite-a-dpu:'+collector_dir,str(o/'diagnostic')],check=True)
for node,p,f in packet_collectors:
 call(node,['touch',packet_dir+'/STOP'],'packet-collector-stop-'+node+'.log')
 p.wait(timeout=20);f.close()
 subprocess.run(v+['cp',node+':'+packet_dir,str(o/('packets-'+node))],check=True)
for capture_name,p,f,e in wire_captures:
 if p.poll() is None:subprocess.run(['sudo','kill','-INT','--','-'+str(p.pid)],check=True)
 p.wait(timeout=15);f.close();e.close()
fixture_post=fixture_snapshot()
(o/'fixture-postcondition.json').write_text(json.dumps(fixture_post,indent=2)+'\n')
original_assertions_preserved=audit_sources('after')
text=(o/'test.log').read_text(errors='replace');plain=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',text).replace('\x00','')
errors=[l.strip() for l in plain.splitlines() if 'ERROR:' in l]
status='pass' if rc==0 and 'TEST PASSED' in plain and 'TEST FAILED' not in plain else 'timeout' if rc in (124,137) else 'fail'
rates=[float(x) for l in plain.splitlines() if '[SUM]' in l for x in re.findall(r'([0-9]+(?:\.[0-9]+)?)\s+MBytes/sec',l)]
summaries=[l for l in plain.splitlines() if re.search(r'\b(sender|receiver)\s*$',l) and re.search(r'\[\s*(?:SUM|\d+)\]',l)]
summary_rates=[float(x) for l in summaries for x in re.findall(r'([0-9]+(?:\.[0-9]+)?)\s+MBytes/sec',l)]
only_rate=original_assertions_preserved and status=='fail' and rc==1 and 'TEST FAILED' in plain and errors and all(re.fullmatch(r'ERROR: (Server|Client) traffic is \d+, lower than limit \d+',l) for l in errors) and rates and max(rates)>0 and summary_rates and all(r>0 for r in summary_rates) and not re.search(r'command not found|No such file or directory|iperf3: error|ping failed',plain)
result={'fixturePreflightPassed':True,'fixtureBaselineRevision':'representors-mkey-headroom-1','fixturePostHealthy':fixture_post['healthy'],'fixtureProfileRevision':'source-ct-1','ctProfileSize':ct,'name':name,'status':status,'acceptance':'accepted_throughput_failure' if only_rate else status,'exitCode':rc,'seconds':round(time.monotonic()-started,1),'resetExitCodes':resets,'observedOffload':samples,'errors':errors,'positiveRateSamples':[r for r in rates if r>0], 'deviceLibrary':infos['suite-a-dpu']['devices'][0]['library'],'dpuCpus':infos['suite-a-dpu']['cpus'],'originalAssertionsPreserved':original_assertions_preserved}
(o/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result),flush=True)

restores=[call(n,['bash','/root/reset-guest.sh','0'],'restore-'+n+'.log') for n in ['suite-a-dpu','suite-b-dpu','suite-a','suite-b']]
normalize_representor_names()
(o/'restored-fixture.json').write_text(json.dumps({'reset_exit_codes':restores,'state':fixture_snapshot()},indent=2)+'\n')
