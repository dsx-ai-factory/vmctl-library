from pathlib import Path
import subprocess,json,sys
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];o=Path('/home/vm/case-evidence')/sys.argv[1];o.mkdir(exist_ok=False);records=[]
def cmd(args):
 p=subprocess.run(v+['shell','suite-b-dpu','--','sudo']+args,capture_output=True,text=True,timeout=100);r={'cmd':args,'rc':p.returncode,'stdout':p.stdout,'stderr':p.stderr};records.append(r);return r
try:
 assert cmd(['bash','/root/reset-guest.sh','0'])['rc']==0
 for pci in ['0000:08:00.0','0000:08:00.1']:
  cmd(['devlink','dev','eswitch','show','pci/'+pci])
  cmd(['devlink','dev','eswitch','set','pci/'+pci,'mode','legacy'])
  cmd(['devlink','dev','eswitch','show','pci/'+pci])
 cmd(['devlink','-j','port','show'])
finally:
 cmd(['bash','/root/reset-guest.sh','0'])
 (o/'probe.json').write_text(json.dumps(records,indent=2)+'\n');print(json.dumps(records),flush=True)
