from pathlib import Path
import subprocess,json
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
code=r'''from pathlib import Path
import subprocess,json,hashlib
p=Path('/etc/systemd/network/04-suite-vfs-unmanaged.network')
assert not p.exists()
before={str(f):f.read_text() for r in ['/etc/systemd/network','/run/systemd/network','/etc/netplan'] for f in Path(r).glob('*') if f.is_file() and f.suffix in ['.network','.yaml']}
j=subprocess.run(['journalctl','-u','systemd-networkd','--since','2026-11-11 21:08:00','--until','2026-11-11 21:09:30','--no-pager','-o','short-iso'],capture_output=True,text=True,check=True)
content='[Match]\nName=enp9s*\n\n[Link]\nUnmanaged=yes\n'
p.write_text(content)
subprocess.run(['networkctl','reload'],check=True)
print(json.dumps({'before_configs':before,'before_networkd_journal':j.stdout,'path':str(p),'content':content,'sha256':hashlib.sha256(p.read_bytes()).hexdigest(),'scope':'Host test PCI slot09 PF/VFs and derived VLAN names only; management MAC rule remains separate.'}))
'''
result={n:json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code])) for n in ['suite-a','suite-b']}
Path('/home/vm/unmanaged-vf-fixture-evidence.json').write_text(json.dumps(result,indent=2)+'\n')
