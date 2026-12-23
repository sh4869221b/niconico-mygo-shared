"""One isolated fixture at a time. Alternate AB order, never run in parallel."""
import os,sys,json
from pathlib import Path
from run40 import sample
dest,app,kinds,rates,loops,*tests=sys.argv[1:]
log=Path(dest)
done={tuple(json.loads(l)[:5]) for l in log.read_text().splitlines()} if log.exists() else set()
for j in range(int(loops)):
    for i,kind in enumerate(kinds.split(',')):
        for rate in map(int,rates.split(',')):
            for spec in tests[::1 if (i+j)%2==0 else -1]:
                key=(spec,app,kind,rate,j)
                if key in done:continue
                build,_,mode=spec.partition('-')
                mode,_,cap=mode.partition(':')
                os.environ['DANMAKU_LIMIT']=cap or '0'
                os.environ['MYGO_PROBE']=mode or 'normal'
                result=sample(build,app,kind,960,rate,'series')
                with log.open("a",encoding="utf8") as out:
                    print(json.dumps([*key,result],separators=(',',':')),file=out)
                print(key,result['attempts'],result['adopted'],result['probe'],flush=True)
