from pathlib import Path
import struct,json,collections,sys,socket

def checksum(data):
 if len(data)%2:data+=b'\0'
 s=sum(struct.unpack('!%dH'%(len(data)//2),data))
 while s>>16:s=(s&65535)+(s>>16)
 return s&65535

def analyze(path):
 stats=collections.Counter();flows={};bad=[];bins=collections.defaultdict(collections.Counter);first=None
 with path.open('rb') as f:
  header=f.read(24)
  if len(header)<24:return {'error':'missing pcap header','bytes':path.stat().st_size}
  magic=header[:4];endian='<' if magic in [b'\xd4\xc3\xb2\xa1',b'\x4d\x3c\xb2\xa1'] else '>';scale=1e9 if magic in [b'\x4d\x3c\xb2\xa1',b'\xa1\xb2\x3c\x4d'] else 1e6
  link=struct.unpack(endian+'I',header[20:24])[0]
  while h:=f.read(16):
   if len(h)!=16:stats['truncated_record']+=1;break
   sec,usec,cap,orig=struct.unpack(endian+'IIII',h);packet=f.read(cap);stats['packets']+=1
   if len(packet)!=cap:stats['truncated_record']+=1;break
   now=sec+usec/scale
   if first is None:first=now
   if link==1:
    proto=int.from_bytes(packet[12:14],'big');at=14;direction='unknown'
   elif link==113:
    proto=int.from_bytes(packet[14:16],'big');at=16;direction='out' if int.from_bytes(packet[:2],'big')==4 else 'in'
   elif link==276:
    proto=int.from_bytes(packet[:2],'big');at=20;direction='out' if packet[10]==4 else 'in'
   else:return {'error':'unsupported link type','link':link}
   while proto in [0x8100,0x88a8] and len(packet)>=at+4:proto=int.from_bytes(packet[at+2:at+4],'big');at+=4
   ip=packet[at:]
   if proto!=0x800 or len(ip)<20 or ip[9]!=6:continue
   ihl=(ip[0]&15)*4;total=int.from_bytes(ip[2:4],'big');tcp=ip[ihl:total]
   if ihl<20 or len(tcp)<20:continue
   thl=(tcp[12]>>4)*4;src=socket.inet_ntoa(ip[12:16]);dst=socket.inet_ntoa(ip[16:20]);sp,dp=struct.unpack('!HH',tcp[:4]);direction=('out' if src=='1.1.1.7' else 'in') if direction=='unknown' and path.name=='ns0.pcap' else direction;key=f'{direction} {src}:{sp}->{dst}:{dp}'
   flow=flows.setdefault(key,collections.Counter());flow['packets']+=1;payload=max(0,total-ihl-thl);flow['payload_bytes']+=payload;flow['last_ms']=round((now-first)*1000)
   flags=tcp[13]
   if flags&2:flow['syn']+=1
   if flags&4:flow['rst']+=1
   if flags&1:flow['fin']+=1
   if flags&16:flow['ack']+=1
   bucket=bins[int(now-first)];bucket[direction+'_packets']+=1;bucket[direction+'_payload']+=payload
   if len(ip)<total:stats['snap_truncated']+=1;continue
   ip_bad=checksum(ip[:ihl])!=65535
   pseudo=ip[12:20]+b'\0\6'+struct.pack('!H',total-ihl)
   tcp_bad=checksum(pseudo+tcp)!=65535
   if ip_bad:flow['bad_ip_checksum']+=1
   if tcp_bad:flow['bad_tcp_checksum']+=1
   if total>1500:flow['large_packets']+=1
   if tcp_bad and total<=1500:flow['bad_tcp_checksum_small']+=1
   if direction=='in' and total<=1500 and (ip_bad or tcp_bad) and len(bad)<20:
    bad.append({'flow':key,'relative_ms':round((now-first)*1000),'ip_bad':ip_bad,'tcp_bad':tcp_bad,'seq':int.from_bytes(tcp[4:8],'big'),'ack':int.from_bytes(tcp[8:12],'big'),'flags':flags,'payload':payload})
 return {'link_type':link,'stats':stats,'flows':flows,'seconds':dict(sorted(bins.items())),'first_bad_received':bad}
for arg in sys.argv[1:]:
 p=Path(arg);result=analyze(p);out=p.with_suffix('.analysis.json');out.write_text(json.dumps(result,indent=2)+'\n');print(json.dumps({'file':str(p),'stats':result.get('stats'),'first_bad_received':result.get('first_bad_received'),'flows':result.get('flows')},indent=2))
