from pathlib import Path
import subprocess,sys,json
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];src=Path('/home/vm/bf4-control-fixture');result={}
for node in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']:
 subprocess.run(v+['shell',node,'--','sudo','mkdir','-p','/root/bf4-control-fixture'],check=True)
 for p in src.iterdir():
  if p.is_file() and p.suffix=='.sh':
   subprocess.run(v+['cp',str(p),node+':/tmp/bf4-control-'+p.name],check=True)
   subprocess.run(v+['shell',node,'--','sudo','install','-m','0644','/tmp/bf4-control-'+p.name,'/root/bf4-control-fixture/'+p.name],check=True)
 result[node]='installed'
print(json.dumps(result))
