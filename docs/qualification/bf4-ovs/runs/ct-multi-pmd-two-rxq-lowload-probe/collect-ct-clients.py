from pathlib import Path
import subprocess,sys,json,time
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];o=Path('/home/vm/case-evidence')/sys.argv[1]
code='from pathlib import Path; import json; print(json.dumps({p.name:p.read_text(errors="replace") for p in sorted(Path("/tmp").glob("iperf3_c_*"))},indent=2))'
p=subprocess.run(v+['shell','suite-a','--','sudo','python3','-c',code],capture_output=True,timeout=30)
(o/'client-logs.json').write_bytes(p.stdout);(o/'client-logs-capture.json').write_text(json.dumps({'exitCode':p.returncode,'timeNs':time.time_ns(),'stderr':p.stderr.decode()},indent=2)+'\n')
