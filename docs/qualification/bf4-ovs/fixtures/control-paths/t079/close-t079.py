from pathlib import Path
import json,re,copy,shutil,hashlib,runpy,collections
R=Path('/home/awrenn/Projects/vmctl-library-weave-devices');B=R/'docs/qualification/bf4-ovs';F=B/'fixtures/control-paths';Q=F/'t079';T=Path('/home/awrenn/tmp/bf4-ovs-next-20261111');digest='sha256:d9c56fac330b399924675a0167a270fbe3ae11354e3e13af941ae06687119dfa'
def write(p,d):p.write_text(json.dumps(d,indent=2)+'\n')
def manifest(folder):write(folder/'manifest.json',{str(p.relative_to(B)):hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(folder.rglob('*')) if p.is_file() and p.name!='manifest.json'})
for label in ['t079-peer-baseline1','t028-peer-regression1']:
 dst=B/'runs'/label
 if not dst.exists():shutil.copytree(T/label,dst)
 manifest(dst)
for label in ['t079-final-baseline-health1','t079-baseline-restore1']:
 if not (Q/label).exists():shutil.copytree(T/label,Q/label)
health=json.loads((Q/'t079-final-baseline-health1/baseline.json').read_text());assert health['state']['healthy'] and not any(health['resets'])
restore=Q/'t079-baseline-restore1';a=json.loads((restore/'before.json').read_text());z=json.loads((restore/'after.json').read_text());fields=['id','disk_path','image','cpus','memory_mib','created_at'];preserved={n:{k:a[n].get(k)==z[n].get(k) for k in fields} for n in a};assert all(all(row.values()) for row in preserved.values())
assert all('d9c56fac330b399924675a0167a270fbe3ae11354e3e13af941ae06687119dfa' in x['library'] for n in z.values() for x in n['devices']);write(Q/'baseline-restore-check.json',{'preserved':preserved,'baseline_digest':digest,'all_device_libraries_match':True})
d=json.loads((B/'inventory.json').read_text());rids={}
for label,tid in [('t079-peer-baseline1','BF4-OVS-T079'),('t028-peer-regression1','BF4-OVS-T028')]:
 folder=B/'runs'/label;raw=json.loads((folder/'result.json').read_text());rid='BF4-OVS-20261112-'+label.upper();rids[tid]=rid
 assert raw['status']=='pass' and raw['exitCode']==0 and raw['originalAssertionsPreserved'] and raw['fixturePreflightPassed'] and raw['fixturePostHealthy'] and not raw['errors']
 assert digest.split(':')[1] in raw['deviceLibrary']
 assert all(v['expectedFiles']==1053 and not v['mismatches'] for phase in ['before','after'] for v in json.loads((folder/f'source-audit-{phase}.json').read_text()).values())
 plain=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',(folder/'test.log').read_text());checks=[]
 for i,(dest,tx,rx,loss) in enumerate(re.findall(r'--- ([^\n]+) ping statistics ---\s*\n(\d+) packets transmitted, (\d+) received,(?:[^%\n]*,)? ([0-9.]+)% packet loss',plain)):
  assert int(tx)==int(rx)>0 and float(loss)==0
  checks.append({'id':'ping_'+str(i),'verdict':'pass','destination':dest,'transmitted':int(tx),'received':int(rx),'packet_loss_percent':float(loss)})
 if tid=='BF4-OVS-T079':
  assert len(checks)==2 and all(c['transmitted']==50 for c in checks)
  zeros=plain.count('Did not find any offloaded connections yet - revalidate');assert zeros==3
  checks.append({'id':'zero_offloaded_icmp','verdict':'pass','completed_checks':zeros,'required_checks':3,'maximum_offloaded_icmp_flows':0})
 else:
  rates=[float(v) for pair in re.findall(r'Validate traffic server: ([0-9.]+)\s*, client: ([0-9.]+)',plain) for v in pair];assert rates and min(rates)>0
  checks.append({'id':'throughput','verdict':'pass','measured_mbytes_per_second':rates})
 rejects=sum('validation-reject: active STC update' in l for p in folder.glob('*device.log') for l in p.read_text(errors='replace').splitlines());assert rejects==0
 checks.append({'id':'live_action_retirement','verdict':'pass','rejections':0})
 if any(r['id']==rid for r in d['runs']):continue
 base=next(r for r in d['runs'] if r['id']==('BF4-OVS-20261111-CONTROL-T079-ROLE-RELOAD-V1' if tid.endswith('079') else 'BF4-OVS-20261111-CONTROL-T028-NS-OWNER-V4'))
 run=copy.deepcopy(base);run.update(id=rid,date='2026-11-12',sweep_id='t079-control-investigation',lab_fixture_snapshot='fixtures/control-paths/qualifications/t079-full-test.json',note='Full unchanged original PASS on baseline d9c5 with T079 fixture correction; no device behavior change. Historical sweep remains unchanged.')
 run['applied_lab_patches']=list(dict.fromkeys(run['applied_lab_patches']+['BF4-PATCH-028']))
 run['results']=[{'test_id':tid,'verdict':'pass','raw_runner_status':'pass','exit_code':0,'seconds':raw['seconds'],'evidence':[str(p.relative_to(B)) for p in sorted(folder.rglob('*')) if p.is_file() and p.name!='manifest.json'],'checks':checks,'throughput_exception':False,'supplemental_functional_failure':False,'functional_checks_complete':True,'failure_categories':[]}];d['runs'].append(run)
files=json.loads((Q/'peer-candidate.json').read_text())['files'];assert all(hashlib.sha256((B/n).read_bytes()).hexdigest()==h for n,h in files.items())
q={'test_id':'BF4-OVS-T079','patch_id':'BF4-PATCH-028','fix_scope':'Explicit PF1 VF and host-PF selectors; provide separate remote DPU uplink-to-host-PF bridges when T079 configures host PF namespaces directly.','full_test_fixed':True,'device_package_changed':False,'device_package_digest':digest,'upstream_assertions_changed':False,'before_run_ids':['BF4-OVS-20261111-CONTROL-T079-ROLE-RELOAD-V1','BF4-OVS-20261112-T079-SELECTOR-QUALIFY1'],'qualification_run_id':rids['BF4-OVS-T079'],'regression_run_id':rids['BF4-OVS-T028'],'source_files':files,'loaded_fixture_hashes':'fixtures/control-paths/t079/loaded-fixture-hashes.json','diagnostic_finding':'fixtures/control-paths/t079/packet-analysis.json','final_health':'fixtures/control-paths/t079/t079-final-baseline-health1/baseline.json','commit_sha':None,'commit_status':'Local, uncommitted; no Git operation authorized this turn.'};write(F/'qualifications/t079-full-test.json',q)
patchid='BF4-PATCH-028'
if not any(p['id']==patchid for p in d['patches']):d['patches'].append({'id':patchid,'scope':'fixture','status':'implemented','issue_ids':['BF4-OVS-I039'],'title':q['fix_scope'],'commit_sha':None,'repository':'vmctl-library-weave-devices','candidate_paths':['docs/qualification/bf4-ovs/fixtures/control-paths/'+n for n in ['control-fixture.sh','namespace-owner.sh','dpdk-representor-selector.sh','host-pf-peer.sh','test-host-pf-peer.sh','qualifications/t079-full-test.json']],'verification_ids':[],'before_fix_run_ids':q['before_run_ids'],'qualification_run_ids':[q['qualification_run_id']],'regression_run_ids':[q['regression_run_id']],'qualification_record':'fixtures/control-paths/qualifications/t079-full-test.json','acceptance':'Full unchanged original PASS on baseline device d9c5; fixture fix, not a device firmware patch. Signed commit mapping pending explicit authorization.'})
i=next(i for i in d['issues'] if i['id']=='BF4-OVS-I039');i.update(title='T079 helper reload, PF1 representor selection and remote host PF endpoint plumbing',status='original_test_passes_fix_uncommitted',next_step='Full original T079 PASS and T028 regression PASS on baseline d9c5. BF4-PATCH-028 is local/uncommitted; preserve exact source hashes for a separately authorized signed commit.',residual_finding='fixtures/control-paths/t079/finding.json');i['observations'].append('Final baseline qualification: T079 two 50/50 zero-loss cross-NIC pings and three zero-offloaded-ICMP checks, original TEST PASSED. T028 regression original PASS. No active-STC retirement rejection; 1053 upstream files unchanged on four nodes before/after both cases. No device behavior changes required.')
for issue in d['issues']:
 if issue.get('sweep_group') and 'BF4-OVS-T079' in issue.get('current_failed_test_ids',[]):
  issue['current_failed_test_ids'].remove('BF4-OVS-T079');issue['current_accepted_test_ids']=list(dict.fromkeys(issue.get('current_accepted_test_ids',[])+['BF4-OVS-T079']))
finding=json.loads((Q/'finding.json').read_text());finding.update(status='original_test_passes',device_package_changed_for_fix=False,confirmed_setup_corrections=['PF1 VF0 and host-PF representors require explicit PF1 selectors in installed OVS/DPDK lookup.','T079 directly configures remote host PF namespaces, omitting the suite standard remote Arm bridge helper. Add one independent remote DPU uplink-to-host-PF bridge per wire; keep DPU switchdev.'],residual=None,next_step=i['next_step'],patch_id=patchid,qualification_record=q,retired_experiment='Forwarding the host legacy-mode request to the DPU disables the remote host gate and admin state. That experimental adapter is retired; host gate policy remains intact.',evidence=['runs/t079-peer-baseline1','runs/t028-peer-regression1','fixtures/control-paths/t079/packet-analysis.json']);write(Q/'finding.json',finding)
v=json.loads((Q/'peer-candidate.json').read_text());v['status']='Full unchanged original PASS on baseline d9c5; T028 regression PASS';write(Q/'peer-candidate.json',v)
# Check the pre-existing device source chain without rewriting the frozen sweep.
name='patches/gre-ipv6-source-snapshot.json';seen=[];source={}
while name:
 assert name not in seen;seen.append(name);s=json.loads((B/name).read_text())
 for k,h in s.get('files',{}).items():source.setdefault(k,h)
 name=s.get('base_snapshot')
assert all(hashlib.sha256((R/k).read_bytes()).hexdigest()==h for k,h in source.items());write(Q/'device-source-chain-check.json',{'baseline_digest':digest,'layers':len(seen),'paths':len(source),'all_match':True,'device_behavior_changes_this_turn':False})
write(B/'inventory.json',d);m=runpy.run_path(str(R/'scripts/bf4-ovs-inventory.py'));m['validate'](d,B);m['export'](d,B)
current={x['test_id']:(r,x) for r in d['runs'] for x in r['results']};counts=dict(collections.Counter(m['acceptance_verdict'](d,*current[t['id']]) for t in d['tests']));assert sum(counts.values())==157
state=json.loads((T/'RUN_STATE.json').read_text());state.update(current_device_digest=digest,current_device_tag='localhost/bf4-ovs-suite:gre-ipv6-fix1',running_jobs=[],acceptance_counts=counts,active_test='BF4-OVS-T079',active_test_status='fixed_original_pass',latest_run=q['qualification_run_id'],next_step='T079 fixed by local fixture PATCH028; original unchanged PASS on baseline d9c5 and T028 regression PASS. Commit only with current specific Git authorization. Next unresolved control case to discuss is T100.',t079_finding=str(Q/'finding.json'),git_authorization='No Git operations authorized or performed in this T079 fix turn.');write(T/'RUN_STATE.json',state)
print(json.dumps({'counts':counts,'qualification':q['qualification_run_id'],'regression':q['regression_run_id'],'device_source_paths_unchanged':len(source)},indent=2))
