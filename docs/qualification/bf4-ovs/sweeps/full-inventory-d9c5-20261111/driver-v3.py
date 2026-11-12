from pathlib import Path
import collections,hashlib,importlib.util,json,re,shutil,subprocess,sys,time
HERE=Path(__file__).resolve().parent
BASE=HERE.parents[1]
REPO=BASE.parents[2]
PLAN=json.loads((HERE/'plan.json').read_text())
CLIENT='/usr/local/bin/vm'
OUTER='bf4-ovs-next-dev'
TMP=Path('/home/awrenn/tmp/bf4-ovs-next-20261111')
spec=importlib.util.spec_from_file_location('inventory',REPO/'scripts/bf4-ovs-inventory.py');inv=importlib.util.module_from_spec(spec);spec.loader.exec_module(inv)

def write(path,value):
 temp=path.with_suffix(path.suffix+'.tmp');temp.write_text(json.dumps(value,indent=2)+'\n');temp.replace(path)
def command(args,**kwargs):return subprocess.run(args,check=True,**kwargs)
def family(name):
 for token in ['e2e','hairpin','meter','mirror','dp-hash','entropy','multiport','geneve','gre','vxlan','ct','sfs']:
  if token in name:return token
 return 'other'
def import_case(row,folder):
 d=json.loads((BASE/'inventory.json').read_text());raw=json.loads((folder/'result.json').read_text());rid='BF4-OVS-20261111-'+folder.name.upper()
 if any(r['id']==rid for r in d['runs']):return
 original_status=raw['status'];status=original_status
 plain=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',(folder/'test.log').read_text(errors='replace') if (folder/'test.log').exists() else '').replace('\x00','')
 reason=None
 if status=='fail' and re.search(r'command not found|ModuleNotFoundError|ImportError:|Missing (?:command|module)\b|COVFILE is not defined',plain):
  status='prerequisite_failure';reason='Required workload tool/module or instrumented build unavailable; see exact raw log. Not attributed to the device.'
 checks=[]
 for i,(destination,tx,rx,loss) in enumerate(re.findall(r'--- ([^\n]+) ping statistics ---\s*\n(\d+) packets transmitted, (\d+) received,(?:[^%\n]*,)? ([0-9.]+)% packet loss',plain)):
  expected_drop=row['id']=='BF4-OVS-T052' and destination=='192:168:1:1::4' and int(tx)==1
  checks.append({'id':'ping_'+str(i),'verdict':('pass' if int(rx)==0 else 'fail') if expected_drop else ('pass' if float(loss)==0 else 'fail'),'transmitted':int(tx),'received':int(rx),'packet_loss_percent':float(loss),'destination':destination,'expectation':'intentional DROP probe' if expected_drop else 'zero reported loss'})

 expected=re.findall(r'Number of filtered rules: (\d+)',plain);actual=re.findall(r'Number of offloaded rules: (\d+)',plain)
 for i,(want,got) in enumerate(zip(expected,actual)):
  checks.append({'id':'doca_offload_'+str(i),'verdict':'pass' if want==got else 'fail','expected_flows':int(want),'offloaded_flows':int(got)})
 if len(expected)!=len(actual):checks.append({'id':'offload_check_complete','verdict':'fail','expected_assertions':len(expected),'actual_assertions':len(actual)})
 for i,(got,want) in enumerate(re.findall(r'Number of offloaded connections (\d+) is at least as expected (\d+)',plain)):
  checks.append({'id':'ct_connections_'+str(i),'verdict':'pass','expected_connections':int(want),'offloaded_connections':int(got)})
 rejects=[p.name+': '+line for p in folder.glob('*device.log') for line in p.read_text(errors='replace').splitlines() if 'validation-reject: active STC update' in line]
 if original_status!='skip':checks.append({'id':'live_action_retirement','verdict':'fail' if rejects else 'pass','rejections':len(rejects),'scope':'Supplemental native model diagnostic; upstream assertions unchanged.'})
 rates=[float(v) for pair in re.findall(r'Validate traffic server: ([0-9.]+)\s*, client: ([0-9.]+)',plain) for v in pair]
 final_lines=[line for line in plain.splitlines() if re.search(r'\b(sender|receiver)\s*$',line) and re.search(r'\[\s*(?:SUM|\d+)\]',line)]
 final_rates=[float(v) for line in final_lines for v in re.findall(r'([0-9]+(?:\.[0-9]+)?)\s+MBytes/sec',line)]
 if rates and any(v==0 for v in rates) and raw.get('acceptance')=='accepted_throughput_failure':rates=final_rates
 if rates:checks.append({'id':'throughput','verdict':'fail' if any(re.search(r'ERROR: (Server|Client) traffic is',e) for e in raw.get('errors',[])) else 'pass','threshold_mbytes_per_second':50,'measured_mbytes_per_second':rates})
 waiver=status=='fail' and raw.get('acceptance')=='accepted_throughput_failure' and not rejects and bool(rates) and all(v>0 for v in rates) and bool(final_rates) and all(v>0 for v in final_rates) and all(c['verdict']=='pass' for c in checks if c['id']!='throughput')
 categories=[]
 if rejects:categories.append('action_retirement')
 if any(c['verdict']=='fail' and c['id'].startswith('ping_') for c in checks):categories.append('packet_loss')
 if any(c['verdict']=='fail' and c['id'].startswith(('doca_offload','offload_check')) for c in checks):categories.append('offload_count_mismatch')
 if status not in ['pass','skip'] and not categories:categories=['throughput'] if waiver else [status if status!='fail' else 'functional_unclassified']
 functional_failure=bool(rejects) or (status=='pass' and any(c['verdict']=='fail' for c in checks if c['id']!='throughput'))
 ev=[str(p.relative_to(BASE)) for p in sorted(folder.rglob('*')) if p.is_file() and p.name!='manifest.json']
 write(folder/'manifest.json',{p:hashlib.sha256((BASE/p).read_bytes()).hexdigest() for p in ev})
 digest='sha256:'+raw['deviceLibrary'].split('/')[-2] if raw.get('deviceLibrary') else PLAN['device_package_digest']
 if digest!=PLAN['device_package_digest']:raise RuntimeError('Device changed during fixed-package sweep')
 snapshot=json.loads((BASE/PLAN['source_snapshot']).read_text())
 result={'test_id':row['id'],'verdict':status,'raw_runner_status':original_status,'exit_code':raw.get('exitCode'),'seconds':raw.get('seconds'),'evidence':ev,'checks':checks,'throughput_exception':bool(waiver),'supplemental_functional_failure':functional_failure,'functional_checks_complete':(status=='pass' or bool(waiver)) and not functional_failure,'failure_categories':categories}
 if reason:result['reason']=reason
 run={'id':rid,'date':'2026-11-11','device_package_digest':digest,'device_source_commit':None,'source_snapshot':PLAN['source_snapshot'],'applied_local_patches':snapshot['patch_ids'],'suite_revision':PLAN['suite_revision'],'original_assertions_preserved':raw.get('originalAssertionsPreserved',False),'results':[result],'sweep_id':PLAN['id'],'classification_revision':3,'fixture_baseline_validated':raw.get('fixturePreflightPassed') is True,'lab_fixture_snapshot':'patches/stable-remote-endpoints/stable-endpoint-fixture-evidence.json','lab_network_snapshot':'patches/unmanaged-test-vfs/unmanaged-vf-fixture-evidence.json','applied_lab_patches':['BF4-PATCH-014','BF4-PATCH-015','BF4-PATCH-016'],'note':'Fixed-package inventory sweep. Original assertions preserved; no fixes between cases. Raw upstream output retained; prerequisite/timeout classification is not a device root-cause claim.'}
 d['runs'].append(run)
 accepted=inv.acceptance_verdict(d,run,result)
 if accepted not in ['pass','accepted_throughput_failure','skip']:
  key=('prerequisite' if status=='prerequisite_failure' else 'timeout' if status=='timeout' else family(row['name']))
  group='full-inventory-'+key
  issue=next((i for i in d['issues'] if i.get('sweep_group')==group),None)
  if issue is None:
   num=max(int(i['id'].rsplit('I',1)[1]) for i in d['issues'])+1
   issue={'id':f'BF4-OVS-I{num:03d}','title':'Full inventory: '+key+' outcomes awaiting triage','status':'investigating','category':'prerequisite' if status=='prerequisite_failure' else 'timeout' if status=='timeout' else 'inventory_untriaged','priority':'P2','test_ids':[],'observations':[],'hypothesis':'Observed outcome group only. No shared root cause or device attribution established.','root_cause_confirmed':False,'candidate_device_paths':[],'next_step':'After full sweep, separate device feature gaps/bugs from fixture prerequisites, provider behavior, expected unsupported paths and timeout budgets.','sweep_group':group}
   d['issues'].append(issue)
  if row['id'] not in issue['test_ids']:issue['test_ids'].append(row['id'])
  issue['observations'].append(rid+': '+accepted+'; '+('; '.join(raw.get('errors',[])[:4]) or 'See immutable raw logs.'))
 write(BASE/'inventory.json',d)
 inv.export(d,BASE)
 current={r['test_id']:(rr,r) for rr in d['runs'] for r in rr['results']}
 counts=dict(collections.Counter(inv.acceptance_verdict(d,*current[t['id']]) if t['id'] in current else 'not_run' for t in d['tests']))
 item={'test_id':row['id'],'name':row['name'],'run_id':rid,'acceptance':accepted,'seconds':raw.get('seconds'),'previous_acceptance':row['previous_acceptance'],'previous_run_id':row['previous_run_id'],'failure_categories':categories}
 return item,counts

def main():
 state=json.loads((HERE/'state.json').read_text()) if (HERE/'state.json').exists() else {'id':PLAN['id'],'status':'running','completed':[],'started_unix':time.time()}
 state.pop('error',None);state['classification_revision']=3
 done={v['test_id'] for v in state['completed']}
 for row in PLAN['tests']:
  if row['id'] in done:continue
  state.update(status='running',current_test=row['id'],current_name=row['name']);write(HERE/'state.json',state)
  print('START '+row['id']+' '+row['name'],flush=True)
  dest=BASE/'runs'/row['label']
  if not dest.exists():
   if row['id']=='BF4-OVS-T003':
    dest.mkdir();source=TMP/'inventory-suite'/row['suite_path'];assert hashlib.sha256(source.read_bytes()).hexdigest()==row['source_sha256']
    write(dest/'result.json',{'name':row['name'],'status':'skip','exitCode':None,'seconds':None,'originalAssertionsPreserved':True})
    write(dest/'prerequisite.json',{'reason':'Requires Bullseye-instrumented OVS source/build and COVFILE; absent in retained lab. Original wrapper otherwise returns a no-op PASS. Existing explicit skip retained.','test_source_sha256':row['source_sha256'],'source':row['suite_path']})
   else:
    with (HERE/'case-driver-output.log').open('a') as log:
     p=subprocess.run([CLIENT,'shell',OUTER,'--','python3','/home/vm/run-inventory-case.py',row['name'],row['label']],stdout=log,stderr=subprocess.STDOUT,timeout=2500)
    command([CLIENT,'cp',OUTER+':/home/vm/case-evidence/'+row['label'],str(dest)],stdout=subprocess.DEVNULL)
    if p.returncode:print('Runner exit '+str(p.returncode)+'; inspecting retained result.',flush=True)
  if not (dest/'result.json').exists():raise RuntimeError('Incomplete case evidence: '+row['id'])
  imported=import_case(row,dest)
  if imported is None:raise RuntimeError('Run imported without sweep checkpoint; reconcile before resume')
  item,counts=imported;state['completed'].append(item);state.update(latest_counts=counts,last_completed_unix=time.time());write(HERE/'state.json',state)
  print('DONE '+json.dumps(item)+' COUNTS '+json.dumps(counts),flush=True)
  if item['acceptance']=='blocked':raise RuntimeError('Lab reset blocked; stop to repair fixture before further cases')
 state.update(status='complete',current_test=None,current_name=None,finished_unix=time.time());write(HERE/'state.json',state)
 command([sys.executable,str(REPO/'scripts/bf4-ovs-inventory.py'),'--check'])
 print('SWEEP COMPLETE '+json.dumps(state['latest_counts']),flush=True)

if __name__=='__main__':
 try:main()
 except BaseException as exc:
  if (HERE/'state.json').exists():
   state=json.loads((HERE/'state.json').read_text());state.update(status='interrupted',error=str(exc));write(HERE/'state.json',state)
  raise
