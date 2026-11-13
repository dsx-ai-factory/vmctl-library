def fixture_snapshot():
 data={};healthy=True
 expected={(0,0):'eth0',(0,1):'eth1',(1,0):'eth2',(1,1):'eth3'}
 for node in ['suite-a-dpu','suite-b-dpu']:
  try:
   info=json.loads(subprocess.check_output(v+['inspect',node],timeout=20))
   p=subprocess.run(shell(node,['devlink','-j','port','show']),capture_output=True,text=True,timeout=20)
   if p.returncode:raise RuntimeError(p.stderr)
   ports=json.loads(p.stdout)['port'];vf={}
   for port in ports.values():
    if port.get('flavour')=='pcivf' and port.get('controller')==1:
     vf[(port['pfnum'],port['vfnum'])]=port.get('netdev')
   log=Path(info['runtime']['log_path'])
   with log.open('rb') as f:f.seek(max(0,log.stat().st_size-4*1024*1024));tail=f.read().decode(errors='replace')
   counts=re.findall(r'\bmkeys=(\d+)',tail)
   exhausted=[line for line in tail.splitlines() if 'resource-reject status=0xf' in line and 'mkeyCommand' in line]
   last=int(counts[-1]) if counts else None
   node_ok=vf==expected and not exhausted and (last is None or last<56)
   data[node]={'vf_representors':{str(k):val for k,val in vf.items()},'expected_representors':{str(k):val for k,val in expected.items()},'last_reported_mkeys':last,'recent_mkey_exhaustion':bool(exhausted),'mkey_exhaustion_samples':exhausted[-3:],'healthy':node_ok,'runtime_boot_id':info['runtime']['boot_id']}
   healthy=healthy and node_ok
  except Exception as exc:data[node]={'healthy':False,'error':str(exc)};healthy=False
 return {'healthy':healthy,'nodes':data,'scope':'Representor set/names and non-invasive native MKey headroom/exhaustion diagnostics. No MR registration or test workload is added.'}

def normalize_representor_names():
 expected={(0,0):'eth0',(0,1):'eth1',(1,0):'eth2',(1,1):'eth3'}
 for node in ['suite-a-dpu','suite-b-dpu']:
  p=subprocess.run(shell(node,['devlink','-j','port','show']),capture_output=True,text=True,timeout=20)
  if p.returncode:continue
  ports=json.loads(p.stdout)['port'];vf={(x['pfnum'],x['vfnum']):x.get('netdev') for x in ports.values() if x.get('flavour')=='pcivf' and x.get('controller')==1}
  if set(vf)!=set(expected) or vf==expected:continue
  mapping=[(vf[key],expected[key]) for key in sorted(expected)]
  code="import subprocess,json,sys; pairs=json.loads(sys.argv[1]); existing={x['ifname'] for x in json.loads(subprocess.check_output(['ip','-j','link','show']))}; assert all(n not in existing or n in {a for a,b in pairs} for a,n in pairs); assert all('ivfrep'+str(i) not in existing for i in range(4));\nfor i,(old,new) in enumerate(pairs):\n subprocess.run(['ip','link','set',old,'down'],check=True);subprocess.run(['ip','link','set',old,'name','ivfrep'+str(i)],check=True)\nfor i,(old,new) in enumerate(pairs):\n subprocess.run(['ip','link','set','ivfrep'+str(i),'name',new],check=True);subprocess.run(['ip','link','set',new,'up'],check=True)\n"
  call(node,['python3','-c',code,json.dumps(mapping)],'representor-names-'+node+'.log')
