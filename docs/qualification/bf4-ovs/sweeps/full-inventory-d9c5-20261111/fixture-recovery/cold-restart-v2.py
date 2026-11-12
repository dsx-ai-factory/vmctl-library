from pathlib import Path
import subprocess,json,sys,shutil
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];label=sys.argv[1];o=Path('/home/vm/update-evidence')/label;o.mkdir(parents=True,exist_ok=False)
nodes=['suite-a','suite-b','suite-a-dpu','suite-b-dpu']
def inspect(n):return json.loads(subprocess.check_output(v+['inspect',n]))
before={n:inspect(n) for n in nodes};(o/'before.json').write_text(json.dumps(before,indent=2)+'\n')
for n in nodes:
 if before[n]['state']=='running':
  with (o/('stop-'+n+'.log')).open('wb') as f:subprocess.run(v+['stop',n],stdout=f,stderr=subprocess.STDOUT,check=True,timeout=180)
  print('stopped '+n,flush=True)
# Existing ordered stack startup coordinates controller restore with host boot.
child=label+'-reconcile'
with (o/'ordered-start.log').open('wb') as f:p=subprocess.run(['python3','/home/vm/update-existing.py','localhost/bf4-ovs-suite:gre-ipv6-fix1',child],stdout=f,stderr=subprocess.STDOUT,timeout=600)
shutil.copytree(Path('/home/vm/update-evidence')/child,o/'ordered-start-evidence')
after={n:inspect(n) for n in nodes};(o/'after.json').write_text(json.dumps(after,indent=2)+'\n')
if p.returncode:raise SystemExit('Ordered start failed; retained evidence '+str(o))
for n in nodes:
 for k in ['id','disk_path','image_hash','created_at','cpus','memory_mib']:assert before[n].get(k)==after[n].get(k),(n,k)
 assert after[n]['state']=='running' and after[n]['runtime']['accelerator']=='kvm'
 if before[n].get('runtime',{}).get('boot_id'):assert before[n]['runtime']['boot_id']!=after[n]['runtime']['boot_id']
 assert {x.get('library') for x in before[n]['devices']}=={x.get('library') for x in after[n]['devices']}
summary={'all_running_after_explicit_stop_start':True,'identities_disks_images_resources_preserved':True,'device_package_unchanged':True};(o/'result.json').write_text(json.dumps(summary,indent=2)+'\n');print(json.dumps(summary),flush=True)
