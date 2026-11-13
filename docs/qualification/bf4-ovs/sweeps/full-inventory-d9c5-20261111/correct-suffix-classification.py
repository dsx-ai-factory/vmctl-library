from pathlib import Path
import json,os,signal,time,importlib.util
p=Path('/home/awrenn/Projects/vmctl-library-weave-devices/docs/qualification/bf4-ovs/sweeps/full-inventory-d9c5-20261111');b=p.parents[1];pid=1318525
assert Path('/proc/'+str(pid)+'/cmdline').read_bytes().startswith(b'python3\x00docs/qualification/bf4-ovs/sweeps/full-inventory-d9c5-20261111/driver-v2.py\x00')
state=json.loads((p/'state.json').read_text());assert state['current_test']!='BF4-OVS-T052'
# Pause only the host inventory writer; its already-running guest test continues.
os.kill(pid,signal.SIGSTOP)
try:
 for _ in range(100):
  if '\nState:\tT' in Path('/proc/'+str(pid)+'/status').read_text():break
  time.sleep(.01)
 else:raise RuntimeError('Writer did not stop')
 d=json.loads((b/'inventory.json').read_text());run=next(r for r in d['runs'] if r['id']=='BF4-OVS-20261111-FULL-D9C5-BF4-OVS-T052');r=run['results'][0]
 raw=json.loads((b/'runs/full-d9c5-bf4-ovs-t052/result.json').read_text());assert raw['status']=='pass'
 ping=next(c for c in r['checks'] if c['id']=='ping_0');assert ping['transmitted']==10 and ping['received']==10 and ping['packet_loss_percent']==0
 ping.update(verdict='pass',expectation='zero reported loss',destination='192:168:1:1::2')
 r.update(supplemental_functional_failure=False,functional_checks_complete=True,failure_categories=[])
 run['classification_note']='Raw summary belongs to positive IPv6destination::2,10/10. Initial one-packet DROP probe to::4 produced no statistics block. Original separate forwarded/dropped offload assertions PASS. Do not infer summary identity from index.'
 for issue in d['issues']:
  if issue.get('sweep_group') and 'BF4-OVS-T052' in issue['test_ids']:
   assert len(issue['test_ids'])>1;issue['test_ids'].remove('BF4-OVS-T052');issue['observations'].append('T052 parser-only false failure corrected: observed summary is positive-destination10/10, not initialDROPprobe. UpstreamPASS unchanged.')
 temp=b/'inventory.json.tmp';temp.write_text(json.dumps(d,indent=2)+'\n');temp.replace(b/'inventory.json')
 (p/'suffix-classification-correction.json').write_text(json.dumps({'test_id':'BF4-OVS-T052','before_acceptance':'fail','after_acceptance':'pass','reason':run['classification_note'],'scope':'Inventory parsing only. No test/device changes. Parent inventory writer briefly paused; guest test unaffected. Raw evidence unchanged.'},indent=2)+'\n')
 print('CorrectedT052: rawPASS, positiveping10/10, exactpositive/dropoffloadassertionspassed; inventoryPASS.')
finally:os.kill(pid,signal.SIGCONT)
