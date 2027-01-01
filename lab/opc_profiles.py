"""Run on the disposable profile test panel only."""
import asyncio,base64,json,secrets,socket,tempfile,urllib.request,urllib.error
from pathlib import Path
from asyncua import Client,ua
from asyncua.crypto.cert_gen import setup_self_signed_certificate
from asyncua.crypto.security_policies import SecurityPolicyBasic256Sha256
from cryptography.x509.oid import ExtendedKeyUsageOID
from cryptography import x509
base='http://127.0.0.1:8743/opcua'
def api(body=None):
 r=urllib.request.Request(base,data=None if body is None else json.dumps(body).encode(),headers={'Content-Type':'application/json'})
 return json.load(urllib.request.urlopen(r,timeout=15))
def invalid(body):
 try:api(body)
 except urllib.error.HTTPError as e:assert e.code==400,e.code
 else:raise AssertionError('bad config accepted')
async def test(d):
 assert not api()['Running']
 key=d/'client.pem';cert=d/'client.der';uri='urn:localhost:studio:test'
 await setup_self_signed_certificate(key,cert,uri,socket.gethostname(),[ExtendedKeyUsageOID.CLIENT_AUTH],{})
 servercert=d/'server.der'
 servercert.write_bytes(urllib.request.urlopen(base+'?cert=1&host=127.0.0.1').read())
 assert x509.load_der_x509_certificate(servercert.read_bytes())
 pw=secrets.token_hex(14)
 body=dict(Action='start',Port=4853,Host='127.0.0.1',Path='Plant/Test',Name='Test UA',Mode='normal',Period=50,IDs=['6ac7f7fa7968b8ef5d20506a'],Policy='Basic256Sha256',Auth='password',Secure=True,EncryptOnly=True,Username='observer',Password=pw,ClientCert=base64.b64encode(cert.read_bytes()).decode(),SessionsLimit=4,SubscriptionsLimit=3,SampleMs=20,HelloSec=5)
 for update in [dict(Host='0.0.0.0'),dict(Secure=False),dict(EncryptOnly=False),dict(Password='bad'),dict(Path='../wrong'),dict(Policy='other'),dict(SessionsLimit=500),dict(SampleMs=1),dict(HelloSec=250),dict(SubscriptionsLimit=-1),dict(ClientCert='YQ==')]:
  invalid(dict(body,**update))
 print('PASS rejected 11 invalid profiles')
 try:st=api(body)
 except urllib.error.HTTPError as e:raise RuntimeError(e.read().decode())
 try:
  assert st['Endpoint']=='opc.tcp://127.0.0.1:4853/Plant/Test' and st['Count']==7
  assert pw not in json.dumps(st) and body['ClientCert'] not in json.dumps(st)
  assert st['Settings']['SampleMs']==20 and st['Settings']['SessionsLimit']==4
  async def client(password):
   c=Client(st['Endpoint'],timeout=6);c.application_uri=uri
   await c.set_security(SecurityPolicyBasic256Sha256,cert,key,server_certificate=servercert)
   c.set_user('observer');c.set_password(password);return c
  other=d/'other.der'
  await setup_self_signed_certificate(key,other,uri,socket.gethostname(),[ExtendedKeyUsageOID.CLIENT_AUTH],{})
  assert other.read_bytes()!=cert.read_bytes()
  original=cert;cert=other
  try:
   async with await client(pw):raise AssertionError('unexpected certificate accepted')
  except ua.UaStatusCodeError as e:assert e.code in [ua.StatusCodes.BadCertificateUntrusted,ua.StatusCodes.BadSecurityChecksFailed],e
  cert=original
  print('PASS rejected different client certificate')
  wrong=await client('bogus-credentials')
  try:
   async with wrong:raise AssertionError('wrong password accepted')
  except ua.UaStatusCodeError as e:assert e.code in [ua.StatusCodes.BadUserAccessDenied,ua.StatusCodes.BadIdentityTokenRejected],e
  print('PASS rejected wrong password')
  async with await client(pw) as c:
   eps=await c.get_endpoints()
   assert eps and all(ep.SecurityMode==ua.MessageSecurityMode.SignAndEncrypt and ep.SecurityPolicyUri.endswith('Basic256Sha256') for ep in eps)
   ns=await c.get_namespace_index('urn:bluetraktor:usepi:signals')
   root=await c.nodes.objects.get_child_from_string(f'/{ns}:USEPI')
   assert await root.get_children()
   class Sink:
    def datachange_notification(self,*a):pass
   sub=await c.create_subscription(100,Sink())
   info=api()
   assert info['Sessions']>=1 and info['Subscriptions']==1,info
   await sub.delete()
   print('PASS encrypted password login, Browse, certificate, endpoint and live diagnostics')
 finally:api({'Action':'stop'})
 assert not api()['Running']
if __name__=='__main__':
 with tempfile.TemporaryDirectory() as d:asyncio.run(test(Path(d)))

