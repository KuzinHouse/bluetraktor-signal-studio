"""One non-retained synthetic sample per idle path, plus independent MQTT readback."""
from pathlib import Path
import json, time, socket, struct, os, select, datetime, urllib.request, hashlib,sys
from urllib.parse import urlencode
prefix='USEPI/SIM/studio-c4b53cc4/'
base='http://127.0.0.1:8751/'
def fetch(url):
 with urllib.request.urlopen(base+url,timeout=6) as r:return json.load(r)
catalog=fetch('catalog')
paths={}
for m in catalog:
 for i,s in enumerate(m['signals']):
  paths.setdefault(s['path'],(m['id'],i,s['key']))
assert len(paths)==2117 and all(not set('+#\\\x00').intersection(p) for p in paths)
paths={k:v for k,v in paths.items() if k.startswith('HTS-001/')}
assert len(paths)==56
def string(s):
 b=s.encode()
 return struct.pack('>H',len(b))+b
def send(c,flag,b):
 n=len(b); h=bytes([flag])
 while n>=128:
  h+=bytes([128+n%128]);n//=128
 c.sendall(h+bytes([n])+b)
def read(c,n):
 b=b''
 while len(b)<n:
  x=c.recv(n-len(b))
  if not x:raise EOFError
  b+=x
 return b
def pkt(c):
 flag=read(c,1)[0];n=0
 for i in range(4):
  v=read(c,1)[0];n+=(v%128)<<(7*i)
  if v<128:break
 assert n<65536
 return flag,read(c,n)
def connect():
 c=socket.create_connection(('demo.blue-traktor.com',1883),8);c.settimeout(5)
 send(c,16,string('MQTT')+bytes([4,2,0,240])+string('probe'+os.urandom(6).hex()))
 assert pkt(c)==(32,bytes(2))
 return c
def now():return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='milliseconds').replace('+00:00','Z')
def unpack(b):
 a=json.loads(b)
 return a[0]['value'],a[0].get('sourceTimestamp') or a[1]['value']
d=Path('reports')/('hts-check-'+str(time.time_ns()))
d.mkdir()
print(d,flush=True)
sent={};seen={};active=set()
f=(d/'mqtt.jsonl').open('x',encoding='utf8')
rx=connect()
send(rx,130,bytes([0,1])+string(prefix+'#')+bytes([0]))
assert pkt(rx)==(144,bytes([0,1,0]))
def drain(seconds):
 until=time.monotonic()+seconds
 while time.monotonic()<until and select.select([rx],[],[],max(0,until-time.monotonic()))[0]:
  flag,b=pkt(rx)
  if flag!=48:continue
  n=int.from_bytes(b[:2],'big')
  key=b[2:n+2].decode()
  if not key.startswith(prefix):continue
  p=key[len(prefix):]
  if p not in paths:continue
  raw=b[n+2:]
  v,ts=unpack(raw)
  if p not in sent:active.add(p)
  if p in sent and raw!=sent[p]:raise ValueError('different payload '+p)
  rec=dict(topic=key,value=v,ts=ts,received=now(),bytes=len(raw),sha256=hashlib.sha256(raw).hexdigest(),match=p in sent,payload=json.loads(raw))
  seen[p]=rec
  print(json.dumps(rec,ensure_ascii=False),file=f,flush=True)
drain(3)
print('active',len(active),flush=True)
tx=connect()
start=time.monotonic()
with (d/'published.jsonl').open('x',encoding='utf8') as log:
 for p,(mid,i,k) in paths.items():
  if p in active:continue
  args=urlencode(dict(id=mid,t=round(time.monotonic()-start,3),mode='normal'))
  packet=fetch('preview?'+args)[i]
  assert packet[0].get('name',packet[0]['@id'])==k
  assert len(packet)==2 and packet[1]=={'@id':'timestamp','@type':'value','value':packet[0]['sourceTimestamp']}
  raw=json.dumps(packet,separators=(',',':'),ensure_ascii=False,allow_nan=False).encode()
  v,ts=unpack(raw)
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

