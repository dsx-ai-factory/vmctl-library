from pathlib import Path
import collections,csv,hashlib,importlib.util,json,subprocess
P=Path(__file__).resolve().parent;B=P.parents[1];R=B.parents[2]
spec=importlib.util.spec_from_file_location('inventory',R/'scripts/bf4-ovs-inventory.py');inv=importlib.util.module_from_spec(spec);spec.loader.exec_module(inv)
s=json.loads((P/'state.json').read_text());assert s['status']=='complete'
assert json.loads((P/'validated-reruns-state.json').read_text())['status']=='complete','Finish validated-baseline reruns first'
d=json.loads((B/'inventory.json').read_text());plan=json.loads((P/'plan.json').read_text())
for tid in ['T045','T046']:assert any(run['id'].endswith('FULL-D9C5-BF4-OVS-'+tid+'-CT-PROFILE') for run in d['runs']), 'Complete CT-profile reruns first'
# Preserve the upstream FAIL while identifying an explicit missing collector prerequisite.
for run in d['runs']:
 if run.get('sweep_id')!=plan['id']:continue
 for result in run['results']:
  if result['test_id']=='BF4-OVS-T003':
   result['reason']=json.loads(next((B/e).read_text() for e in result['evidence'] if e.endswith('/prerequisite.json')))['reason']
  if result['test_id']=='BF4-OVS-T107':
   result.update(verdict='prerequisite_failure',raw_runner_status='fail',throughput_exception=False,functional_checks_complete=False,failure_categories=['prerequisite_failure'],reason='sflowtool collector missing on remote host; original test could not exercise sampling workload.')
   prereq=next(i for i in d['issues'] if i.get('sweep_group')=='full-inventory-prerequisite')
   if result['test_id'] not in prereq['test_ids']:prereq['test_ids'].append(result['test_id'])
   prereq['observations'].append(run['id']+': explicit missing sflowtool collector prerequisite; raw upstream FAIL preserved.')
  if result['test_id']=='BF4-OVS-T153':
   raw=json.loads(next((B/e).read_text() for e in result['evidence'] if e.endswith('/result.json')))
   if any('can not access VF/REP queue config' in e for e in raw.get('errors',[])):
    result.update(verdict='prerequisite_failure',raw_runner_status='fail',throughput_exception=False,functional_checks_complete=False,failure_categories=['prerequisite_failure'],reason='Required VF/REP queue-configuration sysfs paths absent at the local execution endpoint; original workload not reached.')
    prereq=next(i for i in d['issues'] if i.get('sweep_group')=='full-inventory-prerequisite')
    if result['test_id'] not in prereq['test_ids']:prereq['test_ids'].append(result['test_id'])
    prereq['observations'].append(run['id']+': required queue-configuration paths unavailable; original raw FAIL preserved.')

if not any(i.get('sweep_group')=='inventory-fixture-mkey-pressure' for i in d['issues']):
 num=max(int(i['id'].rsplit('I',1)[1]) for i in d['issues'])+1
 finding=json.loads((P/'fixture-recovery/finding.json').read_text())
 d['issues'].append({'id':f'BF4-OVS-I{num:03d}','title':finding['title'],'status':'investigating','category':'device_or_fixture_lifecycle','priority':'P1','test_ids':['BF4-OVS-T085','BF4-OVS-T011'],'observations':finding['observations'],'hypothesis':'Stress/lifecycle resource retention or budget policy can invalidate the baseline; exact trigger needs an isolated reproducer.','root_cause_confirmed':False,'candidate_device_paths':['devices/mlx5/shared/model/mkey_budget.go','devices/mlx5/shared/model/nic_resources.go'],'next_step':'Correlate validated before/after health snapshots with MKey allocation and metadata lifecycle. Fix the resource/lifecycle cause, not subsequent missing-interface symptoms.','sweep_group':'inventory-fixture-mkey-pressure'})
(B/'inventory.json').write_text(json.dumps(d,indent=2)+'\n')
inv.validate(d,B);inv.export(d,B)
latest={r['test_id']:(run,r) for run in d['runs'] if run.get('sweep_id')==plan['id'] for r in run['results']};assert len(latest)==157
counts=collections.Counter();audits=0;audited_runs=0
for run in d['runs']:
 if run.get('sweep_id')!=plan['id']:continue
 assert run['device_package_digest']==plan['device_package_digest']
 for r in run['results']:
  folder=next((B/e).parent for e in r['evidence'] if e.endswith('/result.json'));raw=json.loads((folder/'result.json').read_text())
  if raw['status']=='skip':continue
  assert 'sha256:'+raw['deviceLibrary'].split('/')[-2]==plan['device_package_digest']
  for which in ['before','after']:
   a=json.loads((folder/('source-audit-'+which+'.json')).read_text());assert len(a)==4 and all(v['expectedFiles']==1053 and not v['mismatches'] for v in a.values());audits+=4
  audited_runs+=1
for tid,(run,r) in latest.items():
 outcome=inv.acceptance_verdict(d,run,r);counts[outcome]+=1
 if outcome in ['fail','timeout','blocked']:
  raw=json.loads(next((B/e).read_text() for e in r['evidence'] if e.endswith('/result.json')))
  assert raw.get('fixturePreflightPassed') is True,('Unvalidated unsuccessful outcome',tid)

assert sum(counts.values())==157
# Reconcile checkpoints with latest qualified reruns and classification corrections.
for item in s['completed']:
 run,r=latest[item['test_id']];item.update(run_id=run['id'],acceptance=inv.acceptance_verdict(d,run,r))
s.update(latest_counts=dict(counts),finalized=True,required_post_sweep_reruns_complete=True);(P/'state.json').write_text(json.dumps(s,indent=2)+'\n')
for script in ['report.py','triage.py']:subprocess.run(['python3',str(P/script)],check=True)
catalog={r['test_id']:r for r in csv.DictReader((P/'catalog.csv').open())};report=list(csv.DictReader((P/'results.csv').open()));combined=[]
scope_notes={'BF4-OVS-T029':'Intentionally disables hardware offload.','BF4-OVS-T082':'Legacy-mode crash-handling check.','BF4-OVS-T085':'Memory measurement; raw representor-attachment warnings retained. PASS does not prove every requested representor forwards traffic.','BF4-OVS-T096':'Mixed-representor startup/restart crash regression, without forwarding assertions.','BF4-OVS-T110':'Software metering test.'}
for row in report:
 tid=row['test_id'];run,r=latest[tid];issues=[i for i in d['issues'] if tid in i['test_ids']];ids={i['id'] for i in issues};patches=[p for p in d['patches'] if ids.intersection(p['issue_ids'])]
 combined.append({**row,'features':catalog[tid]['features'],'source_sha256':catalog[tid]['source_sha256'],'issue_ids':';'.join(i['id'] for i in issues),'linked_patch_ids':';'.join(p['id'] for p in patches),'linked_patch_commits':';'.join(p['commit_sha'] for p in patches if p['commit_sha']),'source_snapshot':run['source_snapshot'],'reason':r.get('reason',''),'test_scope_note':scope_notes.get(tid,''),'evidence_directory':str(next((B/e).parent for e in r['evidence'] if e.endswith('/result.json')).relative_to(B))})
with (P/'full-inventory.csv').open('w',newline='') as f:
 w=csv.DictWriter(f,fieldnames=list(combined[0]));w.writeheader();w.writerows(combined)
(P/'verification.json').write_text(json.dumps({'total_unique_tests':157,'latest_outcomes':dict(counts),'executed_run_count_including_CT_profile_reruns':audited_runs,'node_source_audits':audits,'upstream_files_per_node_audit':1053,'all_original_source_audits_match':True,'all_raw_evidence_manifests_validate':True,'device_package_digest':plan['device_package_digest'],'note':'Linked patch commits describe historical issue relationships, not a claim that every current failure is fixed. Original CT-profile mistakes retained separately; qualified reruns determine final outcomes. Memory/negative/software test PASS scope follows original assertions.'},indent=2)+'\n')
(P/'manifest.json').write_text(json.dumps({str(p.relative_to(B)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(P.rglob('*')) if p.is_file() and p.name!='manifest.json' and '__pycache__' not in p.parts},indent=2)+'\n')
f=Path('/home/awrenn/tmp/bf4-ovs-next-20261111/RUN_STATE.json');v=json.loads(f.read_text());v.update(objective='Full157-case fixed-package inventory complete; ready to prioritize fixes.',running_jobs=[],acceptance_counts=dict(counts),latest_run=d['runs'][-1]['id'],next_step='Review full-inventory.csv and triage.csv; separate device bugs/feature gaps from tool, stack/fixture and measurement findings before further device fixes.',sweep_progress={'complete':True,'total_unique_tests':157,'verification':str(P/'verification.json'),'inventory':str(P/'full-inventory.csv')});f.write_text(json.dumps(v,indent=2)+'\n')
print('FINAL INVENTORY '+json.dumps(dict(counts)))
