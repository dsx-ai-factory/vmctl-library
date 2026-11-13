from pathlib import Path
import collections,csv,hashlib,importlib.util,json,re
HERE=Path(__file__).resolve().parent
BASE=HERE.parents[1]
plan=json.loads((HERE/'plan.json').read_text())
d=json.loads((BASE/'inventory.json').read_text())
spec=importlib.util.spec_from_file_location('inventory',BASE.parents[2]/'scripts/bf4-ovs-inventory.py');inv=importlib.util.module_from_spec(spec);spec.loader.exec_module(inv)
latest={res['test_id']:(run,res) for run in d['runs'] if run.get('sweep_id')==plan['id'] for res in run['results']}
rows=[];counts=collections.Counter();changes=collections.Counter();accepted={'pass','accepted_throughput_failure'}
for t in plan['tests']:
 run,result=latest.get(t['id'],(None,None));verdict=inv.acceptance_verdict(d,run,result) if result else 'not_run_in_sweep';counts[verdict]+=1
 previous=t['previous_acceptance']
 if not result:change='pending'
 elif previous is None:change='newly_covered'
 elif verdict in accepted and previous not in accepted:change='now_accepted'
 elif verdict not in accepted|{'skip'} and previous in accepted:change='previously_accepted_now_unsuccessful'
 else:change='same_acceptance_group'
 changes[change]+=1
 raw_path=next((BASE/x for x in result['evidence'] if x.endswith('/result.json')),None) if result else None
 raw=json.loads(raw_path.read_text()) if raw_path else {}
 check_summary=[]
 if result:
  for c in result.get('checks',[]):
   if c['id'].startswith('ping_'):check_summary.append(str(c['received'])+'/'+str(c['transmitted'])+'ping')
   elif c['id'].startswith('doca_offload_'):check_summary.append(str(c['offloaded_flows'])+'/'+str(c['expected_flows'])+'offloads')
 rows.append({'test_id':t['id'],'test':t['name'],'sweep_acceptance':verdict,'upstream_runner_status':raw.get('status',''),'previous_acceptance':previous or 'not_run','change':change,'seconds':raw.get('seconds',''),'checks':';'.join(check_summary),'failure_categories':';'.join(result.get('failure_categories',[])) if result else '', 'errors':' | '.join(raw.get('errors',[])),'run_id':run['id'] if run else '', 'device_package_digest':run['device_package_digest'] if run else plan['device_package_digest']})
with (HERE/'results.csv').open('w',newline='') as f:
 w=csv.DictWriter(f,fieldnames=list(rows[0]));w.writeheader();w.writerows(rows)
issues=[i for i in d['issues'] if any(t in latest and inv.acceptance_verdict(d,*latest[t]) not in accepted|{'skip'} for t in i['test_ids'])]
summary={'sweep_id':plan['id'],'device_package_digest':plan['device_package_digest'],'total_planned':len(plan['tests']),'completed':len(latest),'counts':dict(counts),'changes':dict(changes),'open_issue_ids':[i['id'] for i in issues],'scope':'One157-case pinned OVS-DPDK suite on native emulated BF4, no physical-hardware or liveCX9 claim. Earlier results from other packages are comparison history. No-op codecoverage wrapper skipped for missing instrumented build.','interpretation':'Failures are observed outcomes awaiting device/provider/fixture triage. Previously accepted now unsuccessful is a regression candidate, not a confirmed root cause. Throughput-only acceptance retains raw upstream FAIL and requires complete functional checks and positive completed traffic.'}
(HERE/'summary.json').write_text(json.dumps(summary,indent=2)+'\n')
print(json.dumps({'completed':summary['completed'],'counts':summary['counts'],'changes':summary['changes']}))
