from pathlib import Path
import subprocess,json,re
p=Path('/home/vm/case-evidence/t079-after-t072-peer2');raw=json.loads((p/'result.json').read_text());assert raw['status']=='pass' and raw['exitCode']==0 and not raw['errors'] and raw['originalAssertionsPreserved'] and raw['fixturePostHealthy']
pattern=r'Error attaching device|command takes at most|Failed to add ingress qdisc|does not exist|Cannot find device'
def diagnostics(p):
 text=re.sub(r'\x1b\[[0-9;]*[A-Za-z]','',p.read_text());return [l for l in text.splitlines() if re.search(pattern,l)]
old=diagnostics(Path('/home/vm/case-evidence/t079-after-t100-candidate9/test.log'));new=diagnostics(p/'test.log');assert old==new==['Device "p0" does not exist.'],(old,new)
(p/'baseline-diagnostic-comparison.json').write_text(json.dumps({'matches_prior_qualified_baseline':True,'baseline':'t079-after-t100-candidate9','diagnostics':new,'scope':'Supplemental generic cleanup guard initially stopped on this existing diagnostic. Original T079 raw PASS remains unchanged; no new warning accepted.'},indent=2)+'\n')
print('T079_PASS_WITH_IDENTICAL_BASELINE_DIAGNOSTIC',flush=True)
label='t071-after-t072-peer2';subprocess.run(['python3','/home/vm/run-control-case.py','test-ovs-dpdk-hairpin-multiport-esw-mode-p1-2-p1.sh',label],check=True)
p=Path('/home/vm/case-evidence')/label;r=json.loads((p/'result.json').read_text());assert r['acceptance']=='accepted_throughput_failure' and r['originalAssertionsPreserved'] and r['fixturePostHealthy'],r
assert not diagnostics(p/'test.log')
subprocess.run(['python3','/home/vm/probe-final-fixture.py','t072-peer2-final'],check=True)
print('T072_QUALIFICATION_COMPLETE',flush=True)
