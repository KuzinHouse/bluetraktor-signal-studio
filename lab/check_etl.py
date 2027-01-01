"""Verify an ETL export from one run. Requires source and ETL clocks in UTC."""
import argparse,csv,json,sys
from datetime import datetime,timezone
from pathlib import Path

def micros(s):
    # Integer UTC microseconds, without floating point epoch rounding.
    t=datetime.fromisoformat(s.replace('Z','+00:00'))
    if t.tzinfo is None:raise ValueError('Timestamp requires a UTC offset')
    delta=t-datetime(1970,1,1,tzinfo=timezone.utc)
    return (delta.days*86400+delta.seconds)*1000000+delta.microseconds

def verify(rows,topics,first,ticks):
    bitmaps={k:bytearray(ticks) for k in topics}
    prev={}
    errors=dict(duplicate=0,unexpected=0,offGrid=0,outOfOrder=0,negativeDelay=0,late=0)
    count=0
    max_delay=None
    for r in rows:
        topic=r['topic']
        if topic not in bitmaps:
            errors['unexpected']+=1
            continue
        source=micros(r['sourceTimestamp'])
        delay=micros(r['processedAt'])-source
        n,rem=divmod(source-first,10000)
        if n<0 or n>=ticks or rem:
            errors['offGrid']+=1
            continue
        if bitmaps[topic][n]:
            errors['duplicate']+=1
            continue
        if n<prev.get(topic,-1):errors['outOfOrder']+=1
        prev[topic]=n
        bitmaps[topic][n]=1
        count+=1
        if delay<0:errors['negativeDelay']+=1
        if delay>=10000:errors['late']+=1
        max_delay=delay if max_delay is None else max(max_delay,delay)
    missing={k:a.count(0) for k,a in bitmaps.items() if 0 in a}
    return dict(ok=not missing and not any(errors.values()),expected=len(topics)*ticks,
        received=count,topics=len(prev),missing=sum(missing.values()),missingByTopic=missing,
        maxDelayUs=max_delay,**errors)

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('csv',type=Path)
    parser.add_argument('--prefix',required=True)
    parser.add_argument('--first',required=True,help='scheduled first timestamp, including UTC offset')
    args=parser.parse_args()
    data=json.loads((Path(__file__).resolve().parents[1]/'catalog.json').read_bytes())
    topics={args.prefix.rstrip('/')+'/'+s['path'] for m in data for s in m['signals']}
    if len(topics)!=2117:sys.exit('Unexpected catalog')
    with args.csv.open(encoding='utf-8-sig',newline='') as f:
        result=verify(csv.DictReader(f),topics,micros(args.first),1000)
    print(json.dumps(result,ensure_ascii=False))
    sys.exit(0 if result['ok'] else 1)

