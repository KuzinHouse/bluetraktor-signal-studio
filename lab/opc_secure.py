"""Run only against a disposable local instance configured for this test."""
import asyncio,json,sys,urllib.request,subprocess
from pathlib import Path
from cryptography.x509.oid import ExtendedKeyUsageOID
from asyncua import Client,ua
from asyncua.crypto.cert_gen import setup_self_signed_certificate
from asyncua.crypto.security_policies import SecurityPolicyBasic256Sha256
base='http://127.0.0.1:8738'
def request(data=None):
 req=urllib.request.Request(base+'/opcua',data=json.dumps(data).encode() if data else None,headers={'Content-Type':'application/json'})
 with urllib.request.urlopen(req,timeout=12) as r:return json.load(r)
async def test():
 root=Path('.tools/ua-security');root.mkdir(exist_ok=True)
 key=root/'key.pem';cert=root/'client.der'
 uri='urn:localhost:studio:test'
 await setup_self_signed_certificate(key,cert,uri,'localhost',[ExtendedKeyUsageOID.CLIENT_AUTH],{})
 if request()['Running']:request({'Action':'stop'})
 folder='/tmp/sg-opcua-8738/SignalStudio/opcua'
 subprocess.run(['wsl.exe','--','mkdir','-p',folder+'/trusted'],check=True)
 subprocess.run(['wsl.exe','--','cp',cert.as_posix(),folder+'/trusted/client.der'],check=True)
 cmd=dict(Action='start',Port=4841,Mode='normal',Period=100,Secure=True,IDs=['6ac7f7fa7968b8ef5d20506a'])
 st=request(cmd)
 try:
  assert st['Count']==7 and st['Secure']
  subprocess.run(['wsl.exe','--','cp',folder+'/server.pem',(root/'server.pem').as_posix()],check=True)
  c=Client(st['Endpoint'],timeout=5)
  try:await c.connect_and_get_server_endpoints()
  except ua.UaStatusCodeError as e:assert e.code==ua.StatusCodes.BadSecurityPolicyRejected
  else:raise AssertionError('unsecured discovery')
  c.application_uri=uri
  await c.set_security(SecurityPolicyBasic256Sha256,cert,key,server_certificate=root/'server.pem')
  async with c:
   assert not any(ep.SecurityMode==ua.MessageSecurityMode.None_ for ep in await c.get_endpoints())
   ns=await c.get_namespace_index('urn:bluetraktor:usepi:signals')
   rootnode=await c.nodes.objects.get_child_from_string(f'/{ns}:USEPI')
   assert await rootnode.get_children()
   print('PASS Basic256Sha256 SignAndEncrypt, Browse, no None endpoint, 7 channels')
 finally:request({'Action':'stop'})
asyncio.run(test())

