import sys,json,pathlib,collections
def decode(node):
 if node.get('@type')=='json':return {c.get('name',''):decode(c) for c in node.get('schema',[])}
 return node.get('value')
a=pathlib.Path(sys.argv[1])
def walk(d):
 if isinstance(d,dict):
  for k,v in d.items():
   if isinstance(v,str) and v.startswith('@['):yield d,k,v
   yield from walk(v)

# Номиналы для имитации, не уставки оборудования
base=dict(temp=22,deviceHealth=1,topPressure=145,topTemperature=114,feedTemperature=340,bottomTemperature=355,bottomLevel=55,differentialPressure=18,doseFlow=.75,hotInletTemperature=245,hotOutletTemperature=178,coldInletTemperature=96,coldOutletTemperature=159,hotDifferentialPressure=32,coldDifferentialPressure=26,inletTemperature=260,outletTemperature=348,feedFlow=650,fuelMassFlow=9,tubeSkinTemperature=415,flueGasTemperature=205,flueOxygen=3.8,fireboxDraft=-.08,suctionPressure=120,motiveSteamPressure=920,motiveSteamFlow=4,power=75,speed=1480,windingTemperature=82,dischargePressure=840,flow=170,bearingTemperature=57,vibration=2.1,runHours=3725,pressure=435,interfaceLevel=40,outletSalt=3,outletWater=.16,saltLab=3.1,temperature=82,level=61,massFlow=175,density=842,sulfur=1.1,positionFeedback=58)
base.update(zip(['YIELD-'+k for k in 'NAPHTHA KEROSENE DIESEL AGO LVGO HVGO VR LPG'.split()],[17,9,21,6,8,15,21,3]))
units={'%':65,'kPa':360,'t/h':120,'°C':145,'W/K':82000,'J/kg':24000,'kg':20,'1':.014}
extras={
 'кип · temperature|теплообменник|heat.train|heating':'inletTemperature:°C:88 outletTemperature:°C:64 flow:m³/h:45',
 'кип · pressure|вакуум|vacuum|compress':'pressure:kPa:116 differentialPressure:kPa:6 temperature:°C:31',
 'кип · torque|кип · speed':'speed:rpm:1450 torque:Nm:193 power:kW:29',
 'кип · level|емкости':'level:%:56 inletFlow:m³/h:24 outletFlow:m³/h:24',
 'кип · vibration|foundation ·|baseplate|bearing ·':'vibration:mm/s:1.3 axialDisplacement:mm:0.04 temperature:°C:36',
 'кип · operating_counter':'runHours:h:3725 availability:%:98 utilization:%:72',
 'клапан|valve|position':'positionFeedback:%:63 differentialPressure:kPa:45 flow:m³/h:56',
 'печи|heater':'inletTemperature:°C:260 outletTemperature:°C:350 flueOxygen:%:3.4',
 'пива|пивовар':'temperature:°C:12 pH:pH:4.5 pressure:kPa:176',
 'лаборатория|quality/':'density:kg/m3:844 sulfur:%:1.2 water:%:0.2',
 'desalt':'outletSalt:mg/L:3 outletWater:%:0.18 interfaceLevel:%:46',
 'twin/avt|twin/atmospheric':'topTemperature:°C:114 feedTemperature:°C:340 feedFlow:t/h:655',
 'lubrication|mechanicalseal':'oilTemperature:°C:47 oilPressure:kPa:350 vibration:mm/s:1.4',
 'motorcontrol|кип · electrical':'voltage:V:398 current:A:34 frequency:Hz:50',
 'agricultural machinery':'engineSpeed:rpm:1760 hydraulicPressure:MPa:16 fuelRate:L/h:21',
 'data center|telecom':'latency:ms:8 utilization:%:54 temperature:°C:23',
 'alarm|сигнализации|diagnostics':'eventRate:Hz:0.2 latency:ms:25 availability:%:99',

 'pump|насос|motor|drive|coupling|bearing|агрегат':'speed:rpm:1480 vibration:mm/s:1.6 power:kW:56 bearingTemperature:°C:51',
 'solar|wind|energy|power|electric|grid|battery|charging|энерг':'power:kW:325 voltage:V:398 frequency:Hz:50',
 'water|tank|pipe|valve|header|strainer|seal|flow|гидравл|резервуар':'flow:m³/h:56 pressure:kPa:380 level:%:62',
 'greenhouse|farm|agricultur|building|hvac|cold storage':'temperature:°C:21 humidity:%:61 co2:ppm:620',
 'aircraft|rail|airport|port |logistic|subway|transport':'utilization:%:73 throughput:1/h:125 delay:min:3',
 'sensor|network|scada|iot|opc|controller|источник|канал|связ|diagnostic|integration|систем':'latency:ms:13 availability:%:99.5 eventRate:Hz:32',
 'пив|food|sugar|pharma|dairy':'temperature:°C:18 pH:pH:5.3 fill:%:63',
 'steel|smelter|metal|алюмин|furnace|cement':'temperature:°C:1210 power:kW:1600 output:t/h:21',
 'gas|oil|refin|process|хим|нефт|пар|сырье':'temperature:°C:118 pressure:kPa:475 massFlow:t/h:85',
 'plant|production|factory|manufactur|mill|assembly|завод|robot':'throughput:1/h:82 utilization:%:76 power:kW:186'}
import re
models=[]
dev={}
for f in (a/'devices').glob('????????????????????????.json'):
 r=json.loads(f.read_text('utf8'))['data'];dev[r['selectedPattern']]=r
for f in sorted(a.glob('patterns-list-*.json')):
 for c in json.loads(f.read_text('utf8'))['data']['cards']:
  i=c['id'];title=c['title'].strip() or 'Без имени · '+i[-6:];rows=[]
  if i in dev:
   for b,k,v in walk(decode(dev[i]['data'])):
    p=json.loads(v[1:]);key=p[-2];u=b.get('unitSymbol','°C' if key=='temp-02' else '');kind=b.get('valueKind','number')
    nominal=base.get(key,units.get(u,22))
    if 'EFFICIENCY' in key:nominal=91
    if key=='DATA-COVERAGE':nominal=99
    if 'J-30' in v and key=='suctionPressure':nominal=12
    rows.append(dict(key=key,unit=u,base=nominal,kind=kind,path='/'.join(p[1:-2]),label=b.get('label',key)))
  linked=bool(rows)
  if not linked:
   spec=next((v for k,v in extras.items() if re.search(k,title,re.I)),'coverage:%:96 latency:ms:24 updates:Hz:10')
   for token in spec.split():
    key,u,n=token.split(':');rows.append(dict(key=key,unit=u,base=float(n),kind='number',path='profiles/'+i+'/'+key,label=key))
  models.append(dict(id=i,title=title,linked=linked,schema=(a/'patterns'/(i+'.json')).exists() or i in dev or (a.parent/'site_snapshot/patterns'/(i+'.json')).exists(),signals=rows))
paths=[r['path'] for m in models for r in m['signals']]
print(len(models),len(paths),len(set(paths)),sum(m['linked'] for m in models),sum(len(m['signals']) for m in models if m['linked']))
assert len(paths)==len(set(paths))
pathlib.Path('catalog.json').write_text(json.dumps(models,ensure_ascii=False,indent=1),'utf8')
