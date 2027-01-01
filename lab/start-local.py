import json,urllib.request,time
from pathlib import Path
base='http://127.0.0.1:8713/'
def api(route, body=None):
    req=urllib.request.Request(base+route,data=json.dumps(body).encode() if body is not None else None,headers={'Content-Type':'application/json'})
    with urllib.request.urlopen(req,timeout=7) as r:return json.load(r)
models=api('catalog')
assert len({s['path'] for m in models for s in m['signals']})==2117
assert (api('status')['run'] or {}).get('state','stopped')=='stopped'
cycle=[dict(Mode=m,Seconds=1) for m in ['normal','load','drift','eco','pulse','surge','thermal','unstable','vibration']]
cfg=dict(IDs=[m['id'] for m in models],Cycle=cycle,Mode='normal',Period=10,Live=False,Bundle=False,Prefix='USEPI/SIM/local-preview')
assert len(json.dumps(cfg))<65536
api('start',cfg)
seen=set()
with open('reports/linux-local-run.jsonl','w') as f:
    for j in range(49):
        time.sleep(.23)
        r=api('status')['run']
        assert r['config']==cfg and r['state']!='stopped',r['error']
        if r['state']=='running':
            assert r['channels']==2117 and r['activeMode']==cycle[r['elapsedMs']//1000%9]['Mode']
            seen.add(r['activeMode'])
        f.write(json.dumps({k:v for k,v in r.items() if k!='config'})+'\n')
print('modes',len(seen),'state',r['state'],'channels',r['channels'],'sent',r['sent'],'missed',r['missed'],'late',r['late'],'period',r['config']['Period'],'live',r['config']['Live'])

