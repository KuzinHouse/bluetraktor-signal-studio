import json,sys,subprocess,time,urllib.request
url='http://127.0.0.1:'+str(int(sys.argv[1]))+'/opcua'
def get(extra=''):
 with urllib.request.urlopen(url+extra,timeout=5) as r:return json.load(r)
s=get()
paths=[node['Path'] for node in get('?nodes=1')]
assert len(paths)==len(set(paths))==2117 and s['Period']==10 and s['Running'] and len(s['Cycle'])==9
cmd=['wsl.exe','--exec','chrt','-o','-T','150000','0','env','LD_LIBRARY_PATH=.tools/cua/usr/lib/x86_64-linux-gnu','.tools/ua-full',s['Endpoint'],sys.argv[2],str(s['Namespace'])]
import tempfile
log=tempfile.TemporaryFile()
p=subprocess.Popen(cmd,stdin=subprocess.PIPE,stdout=log,stderr=subprocess.STDOUT)
p.stdin.write(('\n'.join(paths)+'\n').encode());p.stdin.close()
modes=set()
while p.poll() is None:
 modes.add(get()['Mode']);time.sleep(.18)
end=get()
log.seek(0);print(log.read().decode(errors="replace"));log.close()
print('modes',sorted(modes),'skippedDelta',end['Skipped']-s['Skipped'],'overrunsDelta',end['Overruns']-s['Overruns'])
sys.exit(p.returncode or int(len(modes)!=9 or s['Skipped']!=end['Skipped'] or s['Overruns']!=end['Overruns']))



