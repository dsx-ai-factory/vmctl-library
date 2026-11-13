from pathlib import Path
import collections,csv,importlib.util,json,re
P=Path(__file__).resolve().parent;B=P.parents[1]
spec=importlib.util.spec_from_file_location('inventory',B.parents[2]/'scripts/bf4-ovs-inventory.py');inv=importlib.util.module_from_spec(spec);spec.loader.exec_module(inv)
d=json.loads((B/'inventory.json').read_text());latest={r['test_id']:(run,r) for run in d['runs'] if run.get('sweep_id')=='full-inventory-d9c5-20261111' for r in run['results']}
rows=[];groups=collections.defaultdict(list);retire=collections.defaultdict(list)
for tid,(run,r) in sorted(latest.items()):
 verdict=inv.acceptance_verdict(d,run,r)
 if verdict in ['pass','accepted_throughput_failure','skip']:continue
 folder=next((B/x).parent for x in r['evidence'] if x.endswith('/result.json'));raw=json.loads((folder/'result.json').read_text());text=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',(folder/'test.log').read_text(errors='replace') if (folder/'test.log').exists() else '')
 symptoms=[]
 for label,pat in [('queue_configuration_prerequisite',r'can not access VF/REP queue config'),('missing_sflowtool',r'sflowtool missing on remote host'),('stack_command_unsupported',r'is not a valid command'),('missing_hardware_flows',r'ERROR: No offloaded rules\.'),('queue_distribution',r'ERROR: q0='),('missing_mlxdevm',r'mlxdevm: command not found'),('missing_workload_tool_or_module',r'command not found|ModuleNotFoundError|ImportError:|Missing (?:command|module)'),('rdma_queue_pair_creation',r'Unable to create QP|Failed to create QP'),('expected_log_message_missing',r'Did not get expected message'),('lldp_uplink_delivery',r"lldp traffic didn't reach uplink"),('meter_rate_assertion',r'Expected at most \d+ packets|No received packets'),('zero_reported_traffic',r'ERROR: (?:Server|Client) traffic is 0,'),('namespace_attachment',r'Failed to attach device to ns'),('switchdev_setup',r'Failed to set mode switchdev')]:
  if re.search(pat,text):symptoms.append(label)
 for c in r.get('checks',[]):
  if c['verdict']!='fail':continue
  if c['id'].startswith('ping_'):
   label='reported_11_sent_10_received' if c['transmitted']==11 and c['received']==10 else 'reported_connectivity_loss'
   if label not in symptoms:symptoms.append(label)
  if c['id'].startswith(('doca_offload_','offload_check_')) and 'offload_count_assertion' not in symptoms:symptoms.append('offload_count_assertion')
 if verdict=='timeout':symptoms.append('execution_budget_exceeded')
 if verdict=='blocked':symptoms.append('fixture_reset_blocked')
 for file in folder.glob('*device.log'):
  for line in file.read_text(errors='replace').splitlines():
   if 'validation-reject: active STC update' not in line:continue
   if 'live_action_retirement' not in symptoms:symptoms.append('live_action_retirement')
   match=re.search(r'old=([0-9a-f]+) new=',line)
   if match:
    old=bytes.fromhex(match[1]);key='action=0x%02x position=%d param=%s direction=0x%02x'%(old[19],old[18],old[32:36].hex(),old[17]);retire[key].append({'test_id':tid,'evidence':str(file.relative_to(B))})
 if not symptoms:symptoms=['other_assertion_or_setup_failure']
 for tag in symptoms:groups[tag].append(tid)
 rows.append({'test_id':tid,'test':raw['name'],'acceptance':verdict,'upstream_status':raw['status'],'symptoms':';'.join(symptoms),'errors':' | '.join(raw.get('errors',[])),'evidence':str(folder.relative_to(B)),'fixture_profile_note':run.get('fixture_profile_issue','')})
with (P/'triage.csv').open('w',newline='') as f:
 fields=['test_id','test','acceptance','upstream_status','symptoms','errors','evidence','fixture_profile_note'];w=csv.DictWriter(f,fieldnames=fields);w.writeheader();w.writerows(rows)
(P/'triage-summary.json').write_text(json.dumps({'scope':'Observed symptoms only; groups may overlap and do not establish shared root causes. Initial CT-profile mistakes are retained as historical evidence and require the planned correct-profile reruns.','unsuccessful_tests':len(rows),'symptom_groups':dict(groups),'live_stc_retirement_groups':dict(retire)},indent=2)+'\n')
print(json.dumps({'unsuccessful_tests':len(rows),'symptom_counts':{k:len(v) for k,v in groups.items()},'retirement_descriptor_groups':len(retire)}))
