from pathlib import Path
import subprocess,json,time,signal,re
out=Path('/home/vm/ping-count-audit');out.mkdir(exist_ok=False)
a,b='bf4-ping-audit-a','bf4-ping-audit-b';created=[];children=[];commands=[]
def run(args,check=True):
 p=subprocess.run(args,capture_output=True,text=True);commands.append({'argv':args,'exit_code':p.returncode,'stdout':p.stdout,'stderr':p.stderr})
 if check and p.returncode:raise RuntimeError(str(commands[-1]))
 return p
try:
 existing={x.split()[0] for x in run(['ip','netns','list']).stdout.splitlines()}
 if {a,b}&existing:raise RuntimeError('Audit namespace already exists; refusing to reuse')
 for ns in [a,b]:run(['ip','netns','add',ns]);created.append(ns)
 run(['ip','-n',a,'link','add','pa0','type','veth','peer','name','pb0'])
 run(['ip','-n',a,'link','set','pb0','netns',b])
 for ns,dev,addr in [(a,'pa0','198.18.255.1/30'),(b,'pb0','198.18.255.2/30')]:
  run(['ip','-n',ns,'addr','add',addr,'dev',dev]);run(['ip','-n',ns,'link','set','lo','up']);run(['ip','-n',ns,'link','set',dev,'up'])
  run(['ip','netns','exec',ns,'tc','qdisc','add','dev',dev,'root','netem','delay','7ms'])
 for ns,dev,peer,other in [(a,'pa0',b,'198.18.255.2'),(b,'pb0',a,'198.18.255.1')]:
  peerdev='pb0' if peer==b else 'pa0';mac=json.loads(run(['ip','-j','-n',peer,'link','show','dev',peerdev]).stdout)[0]['address'];run(['ip','-n',ns,'neigh','add',other,'lladdr',mac,'dev',dev])
 for ns,dev,label in [(a,'pa0','sender'),(b,'pb0','receiver')]:
  err=(out/(label+'-capture.log')).open('w');p=subprocess.Popen(['ip','netns','exec',ns,'tcpdump','-p','-U','-nn','-i',dev,'-w',str(out/(label+'.pcap')),'icmp'],stdout=subprocess.DEVNULL,stderr=err);children.append((p,err))
 time.sleep(.3)
 phases=[]
 for label,extra,ident in [('deadline',['-w','2'],4242),('count-only',[],4243)]:
  started=time.time_ns();p=run(['ip','netns','exec',a,'ping','-q','-c','10',*extra,'-i','0.01','-e',str(ident),'198.18.255.2','-s','56']);ended=time.time_ns();(out/(label+'.log')).write_text(p.stdout+p.stderr);phases.append({'label':label,'identifier':ident,'start_ns':started,'exit_ns':ended,'exit_code':p.returncode});time.sleep(.3)
 for ns,dev in [(a,'pa0'),(b,'pb0')]:run(['ip','netns','exec',ns,'tc','-s','qdisc','show','dev',dev])
 for p,f in children:p.send_signal(signal.SIGINT);p.wait(timeout=5);f.close()
 children=[]
 counts={}
 for label in ['sender','receiver']:
  decoded=run(['tcpdump','-nn','-tt','-r',str(out/(label+'.pcap'))]).stdout;(out/(label+'-decoded.txt')).write_text(decoded)
  counts[label]={str(ident):{kind:len(re.findall(r'ICMP echo '+kind+r', id '+str(ident)+r',',decoded)) for kind in ['request','reply']} for ident in [4242,4243]}
 (out/'result.json').write_text(json.dumps({'scope':'Isolated veth/netns + deterministic netem delay; no BF4 device involved, no configured packet loss. Does not prove the actual BF4 tail packet arrived.','phases':phases,'capture_counts':counts,'commands':commands},indent=2)+'\n');print(json.dumps({'phases':phases,'counts':counts}),flush=True)
finally:
 for p,f in children:
  if p.poll() is None:p.send_signal(signal.SIGINT);p.wait(timeout=5)
  f.close()
 for ns in reversed(created):run(['ip','netns','delete',ns],check=False)
 (out/'commands-and-cleanup.json').write_text(json.dumps(commands,indent=2)+'\n')
