from pathlib import Path
import importlib.util,json,subprocess,time
P=Path(__file__).resolve().parent;B=P.parents[1]
spec=importlib.util.spec_from_file_location('driver',P/'driver-v3.py');m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
assert json.loads((P/'state.json').read_text())['status']=='complete','Do not overlap main lab sweep'
d=json.loads((B/'inventory.json').read_text())
for tid in ['T045','T046']:assert any(r['id'].endswith('FULL-D9C5-BF4-OVS-'+tid+'-CT-PROFILE') for r in d['runs']),'Run CT-profile corrections first'
planfile=P/'validated-reruns-plan.json';statefile=P/'validated-reruns-state.json'
if planfile.exists():plan=json.loads(planfile.read_text())
else:
 latest={r['test_id']:(run,r) for run in d['runs'] if run.get('sweep_id')==m.PLAN['id'] for r in run['results']};targets=[]
 for tid,(run,r) in sorted(latest.items()):
  outcome=m.inv.acceptance_verdict(d,run,r)
  raw=json.loads(next((B/e).read_text() for e in r['evidence'] if e.endswith('/result.json')))
  if raw.get('fixturePreflightPassed') is True:continue
  if outcome in ['pass','accepted_throughput_failure','skip','prerequisite_failure']:continue
  if any('sflowtool missing' in e or 'can not access VF/REP queue config' in e for e in raw.get('errors',[])):continue
  targets.append(tid)
 # Reproduce the large-representor resource finding once with before/after health.
 if 'BF4-OVS-T085' not in targets:targets.append('BF4-OVS-T085')
 plan={'targets':targets,'scope':'One systematic rerun of previously unsuccessful outcomes lacking validated baseline, plus one large-representor resource diagnostic. Device package and upstream assertions unchanged. Known missing-tool/path prerequisites are not needlessly rerun. All original failures retained.','started_unix':time.time()};m.write(planfile,plan)
state=json.loads(statefile.read_text()) if statefile.exists() else {'status':'running','completed':[]}
done={v['test_id'] for v in state['completed']}
for tid in plan['targets']:
 if tid in done:continue
 row=next(dict(t) for t in m.PLAN['tests'] if t['id']==tid);row['label']+='-validated';dest=B/'runs'/row['label'];rid='BF4-OVS-20261111-'+row['label'].upper()
 state.update(status='running',current_test=tid);m.write(statefile,state)
 print('VALIDATED RERUN '+tid+' '+row['name'],flush=True)
 current=json.loads((B/'inventory.json').read_text())
 if any(r['id']==rid for r in current['runs']):
  existing=next(r for r in current['runs'] if r['id']==rid);item={'test_id':tid,'run_id':rid,'acceptance':m.inv.acceptance_verdict(current,existing,existing['results'][0])}
 else:
  if not dest.exists():
   subprocess.run([m.CLIENT,'shell',m.OUTER,'--','python3','/home/vm/run-inventory-case.py',row['name'],row['label']],check=True,timeout=2500)
   subprocess.run([m.CLIENT,'cp',m.OUTER+':/home/vm/case-evidence/'+row['label'],str(dest)],check=True)
  raw=json.loads((dest/'result.json').read_text());assert raw.get('fixturePreflightPassed') is True
  item,counts=m.import_case(row,dest)
 state['completed'].append(item);m.write(statefile,state);print('VALIDATED DONE '+json.dumps(item),flush=True)
 if item['acceptance']=='blocked':raise RuntimeError('Validated baseline blocked')
state.update(status='complete',current_test=None,finished_unix=time.time());m.write(statefile,state)
print('VALIDATED RERUNS COMPLETE '+str(len(state['completed'])),flush=True)
