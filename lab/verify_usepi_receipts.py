import json,csv,zipfile,hashlib,sys
from pathlib import Path
from collections import Counter
d,h=map(Path,sys.argv[1:3])
prefix='USEPI/SIM/studio-c4b53cc4/'
catalog={s['path'] for m in json.loads(Path('catalog.json').read_text(encoding='utf8')) for s in m['signals']}
def js(x):return json.dumps(x,ensure_ascii=False,separators=(',',':'),sort_keys=True)
def eq(x,y):
 if isinstance(x,dict):return isinstance(y,dict) and x.keys()==y.keys() and all(eq(v,y[k]) for k,v in x.items())
 if isinstance(x,list):return isinstance(y,list) and len(x)==len(y) and all(eq(v,w) for v,w in zip(x,y))
 return x==y and (type(x)==type(y) or type(x) in (int,float) and type(y) in (int,float))
def check(base,paths):
 def read(f):
  rows=[json.loads(l) for l in (base/f).read_text(encoding='utf8').splitlines()]
  assert len(rows)==len(paths)
  assert {r['topic'] for r in rows}=={prefix+k for k in paths}
  return {r['topic'][len(prefix):]:r for r in rows}
 tx=read('published.jsonl')
 rx=read('mqtt.jsonl')
 ui=json.loads((base/'usepi.json').read_text(encoding='utf8'))
 assert paths==set(ui)
 with (base/'audit.csv').open('w',encoding='utf-8-sig',newline='') as f:
  w=csv.writer(f,delimiter=';')
  w.writerow(['Топик','Публикация MQTT','Получено MQTT','Значение УСЕПИ','Сверка значений','UTC источника в MQTT','UTC источника в УСЕПИ','Сверка времени','UTC приёма подписчиком','SHA256 MQTT'])
  for k,r in sorted(rx.items()):
   a=r['payload'];v,t=ui[k]
   raw=json.dumps(a,ensure_ascii=False,separators=(',',':')).encode()
   assert r['match'] and r['sha256']==tx[k]['sha256']==hashlib.sha256(raw).hexdigest()
   assert eq(r['value'],v) and eq(v,tx[k]['value']) and eq(v,a[0]['value'])
   assert tx[k]['ts']==r['ts']==(a[0].get('sourceTimestamp') or a[1]['value'])
   if base==h:assert a[1]['@id']=='timestamp' and a[1]['value']==r['ts']==t
   if base==d and k.startswith('HTS-001/'):assert t=='' and len(a)==1
   else:assert t==r['ts']
   w.writerow([prefix+k,js(tx[k]['value']),js(r['value']),js(v),'OK',r['ts'],t,'OK' if t else 'Не видно в интерфейсе',r['received'],r['sha256']])
 print(base,len(rx),min(r['ts'] for r in rx.values()),max(r['ts'] for r in rx.values()))
 return rx,ui
assert len(catalog)==2117
ht={p for p in catalog if p.startswith('HTS-001/')}
assert len(ht)==56
r,u=check(d,catalog)
s,v=check(h,ht)
dest=Path('reports/USEPI-2117.csv')
with dest.open('w',encoding='utf-8-sig',newline='') as f:
 w=csv.writer(f,delimiter=';')
 w.writerow(['Топик','Серия сверки','Значение MQTT','Значение УСЕПИ','Сверка значений','UTC MQTT','UTC УСЕПИ','Сверка времени','Исходное значение MQTT','Исходное значение УСЕПИ','Исходное UTC MQTT','Исходное UTC УСЕПИ','SHA256 сверенного пакета'])
 for p in sorted(catalog):
  x,y=(s[p],v[p]) if p in ht else (r[p],u[p])
  assert eq(x['value'],y[0]) and x['ts']==y[1]
  w.writerow([prefix+p,'Повтор HTS с timestamp' if p in ht else 'Штатная',js(x['value']),js(y[0]),'OK',x['ts'],y[1],'OK',js(r[p]['value']),js(u[p][0]),r[p]['ts'],u[p][1] or 'Не видно в интерфейсе',x['sha256']])
with dest.open(encoding='utf-8-sig') as f:
 rows=list(csv.reader(f,delimiter=';'))[1:]
 assert len(rows)==len(set(x[0] for x in rows))==2117
 print(Counter(x[1] for x in rows))
with zipfile.ZipFile(dest.with_suffix('.zip'),'w',zipfile.ZIP_DEFLATED) as z:
 z.write(dest,dest.name)
 for base,name in [(d,'original'),(h,'hts-repeat')]:
  for file in ['published.jsonl','mqtt.jsonl','usepi.json','audit.csv']:
   z.write(base/file,name+'/'+file)
 z.writestr('README.txt','''Проверка ветки USEPI/SIM/studio-c4b53cc4/ на demo.blue-traktor.com:1883. Время UTC.
Синтетические сообщения сформированы по каталогу и /preview Signal Studio на 8749. Публикация из контрольного скрипта MQTT без retain, другой клиент подписан на тестовую ветку. В дереве источников BlueTraktor выбран Local Server → SIM → studio-c4b53cc4. Проверены полный путь, значение и доступная метка. Одна запись на уникальный путь. Частота и полнота истории не проверялись.
original — 2117 сообщений, 2117 совпавших значений, 2061 совпавшая метка. У 56 сигналов HTS-001 поле sourceTimestamp внутри объекта не отображается. Пустая строка в usepi.json означает отсутствие видимой метки.
hts-repeat — 56 новых сообщений с дополнительным узлом timestamp, равным sourceTimestamp того же пакета. Проверены повторные значения и метки этого второго замера. Штатный генератор не изменён.
USEPI-2117.csv содержит последнюю подтверждённую пару для каждого пути и отдельные поля исходной серии. Составные значения сравнивались как JSON. published.jsonl — журнал публикаций, mqtt.jsonl — сообщения подписчика, usepi.json — показания из интерфейса.''')
with zipfile.ZipFile(dest.with_suffix('.zip')) as z:assert z.testzip() is None

