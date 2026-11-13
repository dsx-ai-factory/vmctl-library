from pathlib import Path
import importlib.util,json,subprocess
p=Path(__file__).resolve().parent;b=p.parents[1]
spec=importlib.util.spec_from_file_location('driver',p/'driver-v2.py');driver=importlib.util.module_from_spec(spec);spec.loader.exec_module(driver)
state=json.loads((p/'state.json').read_text());assert state['status']=='complete','Finish main sweep first; same lab must not overlap.'
for tid in ['BF4-OVS-T045','BF4-OVS-T046']:
 row=next(dict(r) for r in driver.PLAN['tests'] if r['id']==tid);row['label']+='-ct-profile'
 dest=b/'runs'/row['label']
 if dest.exists():raise RuntimeError('Refusing to overwrite '+str(dest))
 print('CT PROFILE RERUN '+tid,flush=True)
 subprocess.run([driver.CLIENT,'shell',driver.OUTER,'--','python3','/home/vm/run-inventory-case.py',row['name'],row['label']],check=True,timeout=1450)
 subprocess.run([driver.CLIENT,'cp',driver.OUTER+':/home/vm/case-evidence/'+row['label'],str(dest)],check=True)
 print(driver.import_case(row,dest),flush=True)
d=json.loads((b/'inventory.json').read_text())
for run in d['runs']:
 if run['id'] in ['BF4-OVS-20261111-FULL-D9C5-BF4-OVS-T045','BF4-OVS-20261111-FULL-D9C5-BF4-OVS-T046']:
  run['fixture_profile_issue']='Filename-based CT selection incorrectly disabled CT for this source-declared CT workload. RawFAIL preserved; later ct-profile rerun is qualified outcome. Not evidence of a device regression.'
for issue in d['issues']:
 if issue.get('sweep_group')=='full-inventory-e2e':issue['observations'].append('T045/T046 initial4/6offload failures were exercised withCTdisabled by runner naming heuristic. Corrected CT-profile reruns retained separately; initial evidence not attributed to device.')
(b/'inventory.json').write_text(json.dumps(d,indent=2)+'\n')
print('CT PROFILE RERUNS COMPLETE',flush=True)
