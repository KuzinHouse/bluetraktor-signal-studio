import asyncio, json, sys, urllib.request
from asyncua import Client,ua
base='http://127.0.0.1:'+sys.argv[1]
def read(p):
 with urllib.request.urlopen(base+p,timeout=5) as r:return json.load(r)
status=read('/opcua')
paths=sorted({s['path'] for m in read('/catalog') for s in m['signals']})
class Sink:
 def __init__(self): self.changes=[]
 def datachange_notification(self,node,val,data):self.changes.append(val)
async def test():
 async with Client(status['Endpoint'],timeout=10) as c:
  ns=await c.get_namespace_index('urn:bluetraktor:usepi:signals')
  root=await c.nodes.objects.get_child_from_string(f'/{ns}:USEPI')
  assert await root.get_children()
  tags=[c.get_node(ua.NodeId(p,ns)) for p in paths]
  for k in range(0,len(tags),100):
   vals=await c.read_attributes(tags[k:k+100],ua.AttributeIds.Value)
   assert all(v.StatusCode.is_good() and v.SourceTimestamp and v.Value.Value is not None for v in vals)
  assert {x["Path"] for x in read("/opcua?nodes=1")}==set(paths)
  assert len(tags)==status['Count']==2117
  path=next(p for p in paths if p.endswith('/P-101A/measurement/dischargePressure'))
  node=await root.get_child_from_string(''.join(f'/{ns}:{s}' for s in path.split('/')))
  assert node==tags[paths.index(path)]
  v=await node.read_value()
  try:await node.write_value(v)
  except ua.UaStatusCodeError as e:print('write blocked',e.code)
  else:raise AssertionError('read only')
  sink=Sink();sub=await c.create_subscription(10,sink)
  await sub.subscribe_data_change(node,sampling_interval=10.0,queuesize=64)
  modes=set()
  for i in range(12):
   await asyncio.sleep(.2)
   modes.add(read('/opcua')['Mode'])
  await sub.delete()
  assert len(set(sink.changes))>2 and len(modes)>1
  print('PASS',len(tags),'read, namespace',ns,'updates',len(sink.changes),'modes',sorted(modes))
asyncio.run(test())

