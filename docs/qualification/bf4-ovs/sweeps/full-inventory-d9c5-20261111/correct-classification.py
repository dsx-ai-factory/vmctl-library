from pathlib import Path
import collections,importlib.util,json
p=Path(__file__).resolve().parent;b=p.parents[1]
spec=importlib.util.spec_from_file_location('inventory',b.parents[2]/'scripts/bf4-ovs-inventory.py');inv=importlib.util.module_from_spec(spec);spec.loader.exec_module(inv)
d=json.loads((b/'inventory.json').read_text());s=json.loads((p/'state.json').read_text());changes=[]
for run in d['runs']:
 if run.get('sweep_id')!=s['id']:continue
 result=run['results'][0];raw_path=next(b/x for x in result['evidence'] if x.endswith('/result.json'));raw=json.loads(raw_path.read_text())
 if raw['status']=='pass':
  result['verdict']='pass'
  failed=any(c['verdict']=='fail' for c in result.get('checks',[]) if c['id']!='throughput')
  result['supplemental_functional_failure']=failed;result['functional_checks_complete']=not failed
  if failed:
   changes.append({'run_id':run['id'],'raw_verdict':'pass','acceptance':'fail','reason':'Strict functional checks include reported ping loss; upstream PASS preserved.'})
   issue=next(i for i in d['issues'] if i['id']=='BF4-OVS-I020')
   if result['test_id'] not in issue['test_ids']:issue['test_ids'].append(result['test_id'])
   issue['observations'].append(run['id']+' upstreamPASS but11/10ping summary; strict inventoryFAIL. No loss waiver or exact tail evidence for this case.')
 run['classification_revision']=2
for item in s['completed']:
 run=next(r for r in d['runs'] if r['id']==item['run_id']);item['acceptance']=inv.acceptance_verdict(d,run,run['results'][0])
latest={r['test_id']:(run,r) for run in d['runs'] for r in run['results']};s['latest_counts']=dict(collections.Counter(inv.acceptance_verdict(d,*latest[t['id']]) if t['id'] in latest else 'not_run' for t in d['tests']));s['classification_revision']=2;s.pop('error',None)
(b/'inventory.json').write_text(json.dumps(d,indent=2)+'\n');(p/'state.json').write_text(json.dumps(s,indent=2)+'\n')
(p/'classification-correction.json').write_text(json.dumps({'changes':changes,'note':'First driver stopped at next-case boundary using explicit review-hold runner; T045 was not executed. Earlier results and raw logs preserved. Revision2 retains upstream PASS but independently rejects failed functional checks, and recognizes the pinned T052 initial one-packet intentional DROP probe.'},indent=2)+'\n')
print(json.dumps({'corrected':changes,'counts':s['latest_counts']}))
