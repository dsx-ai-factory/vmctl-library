from pathlib import Path
import subprocess,json,hashlib
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
code=r'''from pathlib import Path
import json,hashlib
p=Path('/root/ovs-tests/lab-config.sh');s=p.read_text()
assert "REMOTE_SERVER='peer-host'" in s and "REMOTE_BF_IP='bf-remote'" in s
before=hashlib.sha256(p.read_bytes()).hexdigest()
s=s.replace("REMOTE_SERVER='peer-host'", "REMOTE_SERVER='10.89.81.2'").replace("REMOTE_BF_IP='bf-remote'", "REMOTE_BF_IP='10.89.81.4'")
s+='\n# Remote endpoints retain their identity through serialized remote commands.\n# This retained qualification lab runs suite-a as the test initiator.\n'
p.write_text(s)
print(json.dumps({'before_sha256':before,'after_sha256':hashlib.sha256(p.read_bytes()).hexdigest(),'config':s}))
'''
result={n:json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code])) for n in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']}
Path('/home/vm/stable-endpoint-fixture-evidence.json').write_text(json.dumps(result,indent=2)+'\n')
