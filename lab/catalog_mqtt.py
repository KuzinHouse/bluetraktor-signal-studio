"""One non-retained synthetic sample per idle path, plus independent MQTT readback."""
from pathlib import Path
import json, time, socket, struct, os, select, datetime, urllib.request, hashlib,sys
from urllib.parse import urlencode
prefix='USEPI/SIM/studio-c4b53cc4/'
base='http://127.0.0.1:8751/'
def fetch(url):
 with urllib.request.urlopen(base+url,timeout=6) as r:return json.load(r)
def packets(url):
 # Preserve the exact encoded JSON of each signal, including numeric precision.
 with urllib.request.urlopen(base+url,timeout=6) as r:text=r.read().decode('utf8').strip()
 decoder=json.JSONDecoder()
 assert text[0]=='[' and text[-1]==']'
 pos=1
 while pos<len(text)-1:
  packet,end=decoder.raw_decode(text,pos)
  yield packet,text[pos:end].encode('utf8')
  assert text[end] in ',]'
  pos=end+1
catalog=fetch('catalog')
paths={}
for m in catalog:
 for i,s in enumerate(m['signals']):
  paths.setdefault(s['path'],(m['id'],i,s['key']))
assert len(paths)==2117 and all(not set('+#\\\x00').intersection(p) for p in paths)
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
 c=socket.create_connection(('demo.blue-traktor.com',1883),12);c.settimeout(25)
 send(c,16,string('MQTT')+bytes([4,2,0,240])+string('probe'+os.urandom(6).hex()))
 assert pkt(c)==(32,bytes(2))
 return c
def now():return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='milliseconds').replace('+00:00','Z')
def unpack(b):
 a=json.loads(b)
 assert a[1]['@id']=='timestamp' and a[1]['@type']=='value'
 ts=a[1]['value']
 assert a[0].get('sourceTimestamp',ts)==ts
 return a[0]['value'],ts

def subscribe(sent,seen,active,f):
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
 return rx,drain

