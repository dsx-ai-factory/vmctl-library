from pathlib import Path
import subprocess,json,hashlib
b=Path('/home/awrenn/Projects/vmctl-library-weave-devices/docs/qualification/bf4-ovs')
q=b/'triage/t090-meter-resize-20261112';out=q/'final-health';out.mkdir(exist_ok=True)
outer=['/usr/local/bin/vm','shell','bf4-ovs-next-dev','--']
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
checks={}
for n in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']:
 raw=subprocess.check_output(outer+v+['inspect',n]);(out/(n+'.json')).write_bytes(raw);d=json.loads(raw)
 old=json.loads((b/'triage/t088-multiple-meters-20261112/final-health'/(n+'.json')).read_text())
 checks[n]={'retained_identity_disk_image_resources':all(d.get(k)==old.get(k) for k in ['id','disk_path','config_drive_path','image','image_hash','cpus','memory_mib','created_at']), 'running':d['state']=='running','candidate_package_installed':all('3ae3905df3cf6a32c21f449136931277ac15fa6146e2b41d5ea860751e4b3468' in x['library'] for x in d['devices'] if x.get('library'))}
 if n.endswith('dpu'):
  raw=subprocess.check_output(outer+v+['shell',n,'--','sudo','sha256sum','/usr/sbin/ovs-vswitchd']);(out/(n+'-provider.sha256')).write_bytes(raw)
  checks[n]['provider_unchanged']=raw.decode().split()[0]=='d17d9f0034d3d7be781a765584f96a6ba61f23c585771d26dcee74c0131b0aa0'
  raw=subprocess.check_output(outer+v+['shell',n,'--','sudo','devlink','-j','port','show']);(out/(n+'-ports.json')).write_bytes(raw)
  ports=[p for p in json.loads(raw)['port'].values() if p.get('flavour')=='pcivf']
  checks[n]['representors_healthy']=len(ports)==4 and {p.get('netdev') for p in ports}=={'eth0','eth1','eth2','eth3'}
source=json.loads((b/'patches/t090-wire-serialization/source.json').read_text());hashes={}
for p,sha in source['files'].items():
 remote='/home/vm/src/t090-fix1/bf4/deps/mlx5/model/'+Path(p).name
 hashes[p]=subprocess.check_output(outer+['sha256sum',remote],text=True).split()[0]
 assert hashes[p]==sha
(out/'device-source-hashes.json').write_text(json.dumps(hashes,indent=2)+'\n')
(out/'checks.json').write_text(json.dumps(checks,indent=2)+'\n')
assert all(all(c.values()) for c in checks.values()),checks
print(json.dumps(checks))
