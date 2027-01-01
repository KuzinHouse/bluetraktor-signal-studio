from catalog_mqtt import connect, subscribe, paths, prefix, unpack, packets, send, string, now
from pathlib import Path
import json,time,hashlib,sys
from urllib.parse import urlencode
d=Path(sys.argv[1])
frame=json.loads((d/'snapshot.json').read_text(encoding='utf8'))
assert len(frame)==2117
assert set(frame)==set(paths)
sent={k:v.encode() for k,v in frame.items()}
seen={}
for line in (d/'mqtt.jsonl').read_text(encoding='utf8').splitlines():
 r=json.loads(line);p=r['topic'][len(prefix):]
 assert r['match'] and hashlib.sha256(sent[p]).hexdigest()==r['sha256']
 seen[p]=r
active=set()
f=(d/'mqtt.jsonl').open('a',encoding='utf8')
rx,drain=subscribe(sent,seen,active,f)
drain(3)
tx=connect()
with (d/'retries.jsonl').open('a',encoding='utf8') as log:
 pending=set()
 for p in paths:
  if p in seen:continue
  send(tx,48,string(prefix+p)+sent[p])
  print(json.dumps(dict(topic=prefix+p,at=now(),sha256=hashlib.sha256(sent[p]).hexdigest())),file=log,flush=True)
  pending.add(p)
  drain(.12)
  end=time.monotonic()+60
  while len(pending-seen.keys())>=16 and time.monotonic()<end:drain(.2)
  if len(pending-seen.keys())>=16:raise TimeoutError(p)
  if len(seen)%100==0:print(len(seen),flush=True)
end=time.monotonic()+60
while len(seen)<len(paths) and time.monotonic()<end:drain(.2)
for c in (tx,rx):send(c,224,b'');c.close()
f.close()
assert set(seen)==set(paths)
(d/'latest.json').write_text(json.dumps({k:[v['value'],v['ts']] for k,v in seen.items()},ensure_ascii=False),encoding='utf8')
print('confirmed',len(seen))

