"""Bounded, sequential cycle checks. Does not change CPU affinity or stop other tasks."""
from pathlib import Path
import os,subprocess,time,sys,re
os.chdir(Path(__file__).resolve().parent.parent)
Path('reports').mkdir(exist_ok=True)
cases={'strict':('1','0'),'strict-tcp':('0','0'),'grouped-tcp':('0','1')}
def busy():
    lines=Path('/proc/stat').read_text().splitlines()[0].split()[1:9]
    v=list(map(int,lines))
    return (sum(v),v[3]+v[4])
def wait_for_capacity():
    before=busy()
    for _ in range(30):
        time.sleep(1)
        after=busy()
        idle=(after[1]-before[1])/max(1,after[0]-before[0])
        if idle>=.75:return idle
        before=after
    return idle
def check(case):
    ipc,bundle=cases[case]
    idle=wait_for_capacity()
    name='profileRun'+str(time.time_ns())
    env=dict(os.environ,SG_LAB_BUNDLE=bundle,SG_RECEIVER="usepi",SG_CYCLE_TEST="1",SG_LOCAL_IPC=ipc,GOMAXPROCS="6",GOGC="500",SG_SPLIT="0",SG_ISOLATE="0",SG_READERS="4")
    env.pop('SG_RX_CPUS',None)
    proc=subprocess.run([sys.executable,'lab_linux.py',name],env=env,capture_output=True)
    logfile=Path('reports/parallel-'+name+'.log')
    if not logfile.exists():
        print(proc.stderr.decode()[-600:]);return False
    log=logfile.read_text()
    ok=proc.returncode==0 and 'invalidIntervals=0' in log and 'lateFrames=0 ' in log and 'slotOverruns=0\n' in log and 'sent=2117000 missed=0' in log
    result=f"{case} idleBefore={idle:.1%} file={logfile.name} pass={ok} "+' '.join(re.findall(r'(?:sent|slotOverruns|lateFrames|p99Us|maxUs|invalidIntervals)=\d+',log))
    print(result,flush=True)
    with open('reports/profile-runs.txt','a') as f:print(result,file=f)
    return ok
if __name__=="__main__":
    args=sys.argv[1:] or list(cases)
    if set(args)-cases.keys():sys.exit('Choose strict, strict-tcp or grouped-tcp')
    sys.exit(0 if all([check(case) for case in args]) else 1)

