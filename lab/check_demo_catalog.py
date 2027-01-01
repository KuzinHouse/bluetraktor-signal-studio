from catalog_mqtt import connect, subscribe, paths, prefix, unpack, packets, send, string, now
from pathlib import Path
import json,time,hashlib,sys
from urllib.parse import urlencode
frame=None
if len(sys.argv)>1:
 assert len(sys.argv)==3 and sys.argv[1]=='--snapshot'
 frame=json.loads(Path(sys.argv[2]).read_text(encoding='utf8'))
 assert frame.keys()==paths.keys()
 stamps=set()
 for p,raw in frame.items():
  packet=json.loads(raw)
  assert packet[0].get('name',packet[0]['@id'])==paths[p][2]
  stamps.add(unpack(raw)[1])
 assert len(stamps)==1
d=Path('reports')/('check-'+str(time.time_ns()))
d.mkdir()
if frame is not None:(d/'snapshot.json').write_bytes(Path(sys.argv[2]).read_bytes())
print(d,flush=True)
sent={};seen={};active=set()
f=(d/'mqtt.jsonl').open('x',encoding='utf8')
rx,drain=subscribe(sent,seen,active,f)
drain(3)
print('active',len(active),flush=True)
assert not active, 'test paths are active'
tx=connect()
start=time.monotonic()
with (d/'published.jsonl').open('x',encoding='utf8') as log:
 for p,(mid,i,k) in paths.items():
  if p in active:continue
  if frame is not None:
   raw=frame[p].encode('utf8')
   packet=json.loads(raw)
  else:
   args=urlencode(dict(id=mid,t=round(time.monotonic()-start,3),mode='normal'))
   packet,raw=list(packets('preview?'+args))[i]
  assert packet[0].get('name',packet[0]['@id'])==k
  v,ts=unpack(raw)
  if p.startswith('HTS-001/'):
   assert len(packet)==2 and packet[0]['sourceTimestamp']==ts
  sent[p]=raw
  send(tx,48,string(prefix+p)+raw)
  print(json.dumps(dict(topic=prefix+p,ts=ts,value=v,sha256=hashlib.sha256(raw).hexdigest()),ensure_ascii=False),file=log,flush=True)
  drain(.048)
  if len(sent)%500==0:print(len(sent),len(seen),flush=True)
for i in range(50):
 if len(seen)==len(paths):break
 drain(.2)
for c in (tx,rx):send(c,224,b'');c.close()
f.close()
print('sent',len(sent),'seen',len(seen),'missing',list(paths.keys()-seen.keys())[:6])
(d/'latest.json').write_text(json.dumps({k:[v['value'],v['ts']] for k,v in seen.items()},ensure_ascii=False),encoding='utf8')
assert set(paths)==set(seen)
assert all(v['match'] for v in seen.values())


