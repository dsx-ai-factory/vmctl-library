from pathlib import Path
import subprocess,sys,json,time
label=sys.argv[1]
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
o=Path('/home/vm/tos-trace-evidence')/label;o.mkdir(parents=True,exist_ok=False)
code='''import subprocess,time,json
end=time.monotonic()+100
while time.monotonic()<end:
 started=time.time_ns()
 try:
  p=subprocess.run(['ovs-appctl','dpctl/dump-flows','-m'],capture_output=True,text=True,timeout=2)
  flows=[l for l in p.stdout.splitlines() if 'tcp(' in l]
  if flows:print(json.dumps({'timeNs':started,'durationNs':time.time_ns()-started,'flows':flows}),flush=True)
 except subprocess.TimeoutExpired:print(json.dumps({'timeNs':started,'timeout':True}),flush=True)
 time.sleep(0.1)
'''
with (o/'flow-timeline.jsonl').open('wb') as log:
 watch=subprocess.Popen(v+['shell','suite-a-dpu','--','sudo','python3','-u','-c',code],stdout=log,stderr=subprocess.STDOUT)
 try:
  rc=subprocess.call(['python3','/home/vm/run-case.py','test-ovs-dpdk-modify-tos.sh',label])
 finally:
  try:watch.wait(timeout=105)
  except subprocess.TimeoutExpired:watch.terminate();watch.wait(timeout=10)
(o/'diagnostic-result.json').write_text(json.dumps({'runnerExitCode':rc,'watchExitCode':watch.returncode,'note':'Read-only high-frequency flow sampler; original upstream script/helpers unchanged.'},indent=2)+'\n')
raise SystemExit(rc)
