from pathlib import Path
import json,subprocess,sys,time
out=Path(sys.argv[1]);out.mkdir(exist_ok=False);captures={};deadline=time.monotonic()+180;last=0
with (out/'snapshots.jsonl').open('w') as stream:
 try:
  while time.monotonic()<deadline and not (out/'STOP').exists():
   ns=subprocess.run(['ip','netns','list'],capture_output=True,text=True,timeout=2)
   targets={'root':[]} | {l.split()[0]:['ip','netns','exec',l.split()[0]] for l in ns.stdout.splitlines()}
   for name,prefix in targets.items():
    if name not in captures:
     f=(out/(name+'-tcpdump.log')).open('wb');p=subprocess.Popen(prefix+['tcpdump','-U','-n','-i','any','-w',str(out/(name+'.pcap')),'arp or icmp'],stdout=f,stderr=subprocess.STDOUT);captures[name]=(p,f)
   now=time.monotonic()
   if now-last>0.5:
    last=now
    cmds=[['ovs-vsctl','--timeout=1','--format=json','--columns=name,options,ofport,error,statistics','list','Interface'],['ovs-appctl','--timeout=1','dpctl/dump-flows','-m','--names']] if Path('/sys/bus/pci/devices/0000:08:00.0').exists() else []
    cmds += [prefix+['ip','-j','address','show'] for prefix in targets.values()]
    for cmd in cmds:
     try:
      p=subprocess.run(cmd,capture_output=True,text=True,timeout=2);stream.write(json.dumps({'time_ns':time.time_ns(),'cmd':cmd,'rc':p.returncode,'stdout':p.stdout,'stderr':p.stderr})+'\n');stream.flush()
     except subprocess.TimeoutExpired:pass
   time.sleep(.1)
 finally:
  for p,f in captures.values():
   if p.poll() is None:p.terminate()
   p.wait(timeout=5);f.close()
