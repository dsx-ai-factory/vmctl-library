from pathlib import Path
import subprocess,json,sys
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];label=sys.argv[1];o=Path('/home/vm/update-evidence')/label;o.mkdir(parents=True,exist_ok=False)
nodes=['suite-a','suite-b','suite-a-dpu','suite-b-dpu']
def inspect(n):return json.loads(subprocess.check_output(v+['inspect',n]))
def run(args,name,timeout=180):
 with (o/(name+'.log')).open('wb') as f:subprocess.run(v+args,stdout=f,stderr=subprocess.STDOUT,check=True,timeout=timeout)
 print(name,flush=True)
before={n:inspect(n) for n in nodes};(o/'before.json').write_text(json.dumps(before,indent=2)+'\n')
for n in nodes:run(['stop',n],'stop-'+n)
for n in nodes[2:]:
 run(['start','--accelerator','kvm',n],'start-'+n)
 run(['shell',n,'--','sudo','bash','/root/reset-guest.sh','0'],'reset-'+n)
for n in nodes[:2]:
 run(['start','--accelerator','kvm',n],'start-'+n)
 run(['shell',n,'--','sudo','bash','/root/reset-guest.sh','0'],'reset-'+n)
after={n:inspect(n) for n in nodes};(o/'after.json').write_text(json.dumps(after,indent=2)+'\n')
for n in nodes:
 for k in ['id','disk_path','image_hash','created_at','cpus','memory_mib']:assert before[n].get(k)==after[n].get(k),(n,k)
 assert after[n]['state']=='running' and after[n]['runtime']['accelerator']=='kvm'
 assert before[n]['runtime']['boot_id']!=after[n]['runtime']['boot_id']
 assert {x.get('library') for x in before[n]['devices']}=={x.get('library') for x in after[n]['devices']}
summary={'all_restarted':True,'identities_disks_images_resources_preserved':True,'device_package_unchanged':True};(o/'result.json').write_text(json.dumps(summary,indent=2)+'\n');print(json.dumps(summary),flush=True)
