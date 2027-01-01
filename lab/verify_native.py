"""Verify one native publication per unique topic against MQTT and USEPI."""
from pathlib import Path
import sys,json,hashlib,csv,zipfile
from collections import Counter
from datetime import datetime
d=Path(sys.argv[1])
base='USEPI/SIM/studio-c4b53cc4/'
paths={s['path'] for m in json.loads(Path('catalog.json').read_text(encoding='utf8')) for s in m['signals']}
assert len(paths)==2117
def load(name):
 rows=[json.loads(line) for line in (d/name).read_text(encoding='utf8').splitlines()]
 assert len(rows)==len(paths) and {r['topic'] for r in rows}=={base+p for p in paths}
 return {r['topic'][len(base):]:r for r in rows}
def same(x,y):
 if type(x) in (float,int):return type(y) in (float,int) and x==y
 if type(x)!=type(y):return False
 if isinstance(x,dict):return x.keys()==y.keys() and all(same(x[k],y[k]) for k in x)
 if isinstance(x,list):return len(x)==len(y) and all(same(a,b) for a,b in zip(x,y))
 return x==y
def js(x):return json.dumps(x,ensure_ascii=False,sort_keys=True,separators=(',',':'))
pub,rx=load('published.jsonl'),load('mqtt.jsonl')
source='Сигналы из /preview Signal Studio на 8751.'
if (d/'snapshot.json').exists():
 frame=json.loads((d/'snapshot.json').read_text(encoding='utf8'))
 assert frame.keys()==paths and len({r['ts'] for r in rx.values()})==1
 for k,raw in frame.items():
  assert hashlib.sha256(raw.encode('utf8')).hexdigest()==rx[k]['sha256']
 source='Срез локального MQTT с одной общей меткой UTC. Проверены исходные байты всех сообщений по SHA-256.'
for k,r in rx.items():
 a=r['payload']
 assert r['sha256']==pub[k]['sha256'] and r['match']
 assert same(a[0]['value'],pub[k]['value']) and same(a[0]['value'],r['value'])
 assert a[1]=={'@id':'timestamp','@type':'value','value':r['ts']} and r['ts']==pub[k]['ts']
 assert len(r['ts'])==24 and r['ts'].endswith('Z') and datetime.fromisoformat(r['ts'].replace('Z','+00:00'))
 if k.startswith('HTS-001/'):assert len(a)==2 and a[0]['sourceTimestamp']==r['ts']
print('MQTT verified',len(rx),Counter(k.split('/')[0] for k in rx))
if '--mqtt-only' in sys.argv:sys.exit(0)
ui=json.loads((d/'usepi.json').read_text(encoding='utf8'))
assert set(ui)==paths
with (d/'results.csv').open('w',encoding='utf-8-sig',newline='') as f:
 out=csv.writer(f,delimiter=';')
 out.writerow(['Топик','Публикация','Подписчик MQTT','УСЕПИ','Метка публикации UTC','Метка MQTT UTC','Метка УСЕПИ UTC','sourceTimestamp HTS','Проверка значений','Проверка времени','Получено подписчиком UTC','SHA256'])
 for k in sorted(paths):
  r=rx[k];v,ts=ui[k]
  assert same(r['value'],v) and ts==r['ts'],(k,v,ts,r['value'],r['ts'])
  out.writerow([base+k,js(pub[k]['value']),js(r['value']),js(v),pub[k]['ts'],r['ts'],ts,r['payload'][0].get('sourceTimestamp',''),'OK','OK',r['received'],r['sha256']])
times=[r['ts'] for r in rx.values()]
retries=(d/'retries.jsonl').read_text(encoding='utf8').splitlines() if (d/'retries.jsonl').exists() else []
for line in retries:
 retry=json.loads(line)
 assert retry['topic'].startswith(base) and retry['sha256']==pub[retry['topic'][len(base):]]['sha256']
(d/'README.txt').write_text(f"""Сверка 2117 уникальных путей. С {min(times)} по {max(times)}.
Брокер demo.blue-traktor.com:1883. Ветка {base}
{source} MQTT-клиент опубликовал без retain каждый штатный JSON без добавления полей. Дополнительных отправок при отсутствии подтверждения — {len(retries)}. Второе подключение проверило байты каждого сообщения. Показания УСЕПИ прочитаны в дереве источников Local Server по полным адресам. Составные значения сравниваются как JSON, метки UTC как строки. Приём подписчиком и время источника различаются.
В одной серии 2117 совпавших значений и 2117 совпавших меток. В 56 сообщениях HTS-001 дополнительно проверено равенство sourceTimestamp и timestamp. Это разовая сверка, без измерения пропускной способности ETL.
""",encoding='utf8')
with zipfile.ZipFile(d/'results.zip','w',zipfile.ZIP_DEFLATED) as z:
 for name in ['README.txt','results.csv','published.jsonl','mqtt.jsonl','usepi.json']:z.write(d/name,name)
 z.write(__file__,'lab/verify_native.py')
 z.write('catalog.json')
 for name in ['snapshot.json','local.log','receipts.log','retries.jsonl']:
  if (d/name).exists():z.write(d/name,name)
with zipfile.ZipFile(d/'results.zip') as z:assert z.testzip() is None
print('USEPI verified',len(ui))


