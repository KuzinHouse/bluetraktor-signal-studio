"""Local report for comparing visible USEPI source rows to MQTT receipts."""
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from pathlib import Path
import csv,json,sys,html,os
base=Path(sys.argv[1])
prefix='USEPI/SIM/studio-c4b53cc4/'
mqtt=json.loads((base/'latest.json').read_text(encoding='utf8'))
assert len(mqtt)==2117
save=base/'usepi.json'
records=json.loads(save.read_text(encoding='utf8')) if save.exists() else {}
def render():
 match=0
 temp=base/'audit.tmp'
 with temp.open('w',encoding='utf-8-sig',newline='') as f:
  out=csv.writer(f,delimiter=';')
  out.writerow(['Топик','MQTT','UTC MQTT','УСЕПИ','UTC УСЕПИ','Сверка'])
  for k,v in sorted(mqtt.items()):
   pair=records.get(k,[None,None])
   ok=v==pair and type(v[0]) is type(pair[0]) or v==pair and type(v[0]) in (float,int) and type(pair[0]) in (float,int)
   match+=int(ok)
   out.writerow([prefix+k,*v,*pair,'OK' if ok else 'Расхождение' if k in records else 'Не проверено'])
 temp.replace(base/'audit.csv')
 doc='''<!doctype html><meta charset=utf-8><title>Контроль УСЕПИ</title><style>body{font:16px system-ui;background:#141920;color:#eee;margin:3%}summary,button{cursor:pointer}textarea,button{display:block;margin:1em 0;padding:12px;border-radius:6px}textarea{width:90%}button{background:#3579ff;color:white}pre{white-space:pre-wrap;word-break:break-all}</style><h2>УСЕПИ · Сверка с MQTT</h2>'''
 doc+=f'<p>MQTT {len(mqtt)} · УСЕПИ {len(records)} · Совпало {match}</p><a style="color:skyblue" href="/audit.csv">Скачать CSV</a>'
 doc+='<form method=post><textarea required name=values aria-label="Показания УСЕПИ" placeholder="Вставьте JSON с парами значение и время по путям"></textarea><button>Сверить показания</button></form>'
 for label,table in [('Журнал MQTT',mqtt),('Показания УСЕПИ',records)]:
  doc+='<details><summary>'+label+'</summary><pre>'+html.escape(json.dumps(table,ensure_ascii=False))+'</pre></details>'
 return doc.encode()
from urllib.parse import parse_qs
class Handler(BaseHTTPRequestHandler):
 def log_message(self,*a):pass
 def do_GET(self):
  if self.path=='/audit.csv':
   data=(base/'audit.csv').read_bytes();typ='text/csv'
  elif self.path=='/':data=render();typ='text/html; charset=UTF-8'
  else:return self.send_error(404)
  self.send_response(200);self.send_header('Content-Type',typ);self.send_header('Cache-Control','no-store');self.end_headers();self.wfile.write(data)
 def do_POST(self):
  if self.headers.get('Origin')!='http://127.0.0.1:8876' or self.path!='/':return self.send_error(403)
  try:
   a=json.loads(parse_qs(self.rfile.read(min(900000,int(self.headers['Content-Length']))).decode())['values'][0])
   assert all(k in mqtt and len(v)==2 and type(v[1])==str and type(v[0]) in (str,bool,int,float,dict,list) for k,v in a.items())
  except Exception:return self.send_error(400)
  records.update(a)
  tmp=base/'rows.tmp'
  tmp.write_text(json.dumps(records,ensure_ascii=False),encoding='utf8');tmp.replace(save)
  self.send_response(303);self.send_header('Location','/');self.end_headers()
render()
ThreadingHTTPServer(('127.0.0.1',8876),Handler).serve_forever()
