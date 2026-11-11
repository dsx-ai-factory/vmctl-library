from pathlib import Path
import subprocess,json,time,threading,re,sys
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
image,label=sys.argv[1:]
assert re.fullmatch(r'[-a-zA-Z0-9_:/.]+',image) and re.fullmatch(r'[-a-zA-Z0-9_]+',label)
o=Path('/home/vm/update-evidence')/label;o.mkdir(parents=True,exist_ok=False)
nodes=['suite-a','suite-b','suite-a-dpu','suite-b-dpu']
def inspect(n):return json.loads(subprocess.check_output(v+['inspect',n],stderr=subprocess.DEVNULL))
before={n:inspect(n) for n in nodes};(o/'before.json').write_text(json.dumps(before,indent=2))
p=Path('/home/vm/suite.yaml');s=p.read_text();s=re.sub(r'image: localhost/bf4-ovs-suite:[^\s]+','image: '+image,s);p.write_text(s);(o/'suite.yaml').write_text(s)
# Restore controller switchdev mode as each existing guest reboots. This also
# releases a host driver waiting for its controller's firmware initialization.
errors=[]
def controller(n):
 deadline=time.monotonic()+240
 while time.monotonic()<deadline:
  try:
   info=inspect(n)
   if info.get('runtime',{}).get('boot_id')!=before[n].get('runtime',{}).get('boot_id') and info.get('runtime'):
    r=subprocess.run(v+['shell',n,'--','sudo','bash','/root/reset-guest.sh','0'],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=70)
    (o/(n+'-restore.log')).write_bytes(r.stdout)
    if r.returncode==0:print(n,'controller restored',flush=True);return
  except (subprocess.CalledProcessError,subprocess.TimeoutExpired):pass
  time.sleep(2)
 errors.append(n+' controller restore timed out')
threads=[threading.Thread(target=controller,args=(n,)) for n in nodes if n.endswith('-dpu')]
for t in threads:t.start()
with (o/'stack-update.log').open('wb') as f:r=subprocess.run(v+['stack','up','-f',str(p),'--force'],stdout=f,stderr=subprocess.STDOUT)
for t in threads:t.join()
after={n:inspect(n) for n in nodes};(o/'after.json').write_text(json.dumps(after,indent=2))
for n in nodes:
 if before[n]['id']!=after[n]['id']:errors.append(n+' identity changed')
 if before[n].get('image')!=after[n].get('image'):errors.append(n+' root image changed')
summary={'image':image,'stackExitCode':r.returncode,'errors':errors,'identitiesPreserved':all(before[n]['id']==after[n]['id'] for n in nodes)}
(o/'result.json').write_text(json.dumps(summary,indent=2));print(json.dumps(summary),flush=True)
raise SystemExit(1 if r.returncode or errors else 0)
