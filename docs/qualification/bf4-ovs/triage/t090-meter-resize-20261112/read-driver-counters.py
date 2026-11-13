from pathlib import Path
import subprocess,json,time
out={'time_unix':time.time(),'interfaces':{}}
for p in Path('/sys/class/net').iterdir():
 if not (p/'device').exists():continue
 r=subprocess.run(['ethtool','-S',p.name],capture_output=True,text=True)
 out['interfaces'][p.name]={'exit_code':r.returncode,'stdout':r.stdout,'stderr':r.stderr}
for ns in ['ns0','ns1']:
 r=subprocess.run(['ip','netns','exec',ns,'ip','-j','link','show'],capture_output=True,text=True)
 if r.returncode:continue
 for p in json.loads(r.stdout):
  if p['ifname']=='lo':continue
  r=subprocess.run(['ip','netns','exec',ns,'ethtool','-S',p['ifname']],capture_output=True,text=True)
  out['interfaces'][ns+'/'+p['ifname']]={'exit_code':r.returncode,'stdout':r.stdout,'stderr':r.stderr}
print(json.dumps(out,indent=2))
