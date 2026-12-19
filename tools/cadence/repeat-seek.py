"""Track native seek transitions independently from the application clock."""
import json, os, subprocess, sys
from pathlib import Path
targets=list(zip(sys.argv[3::2],sys.argv[4::2]))
assert len(targets)==3, targets
columns=['Stage','Start','Media','PTS','OverlayMS','NativeRate','DefaultRate','NativePaused','NativeReady','Seeking','Buffer','Probe','Glyphs','Batches','Software']
def pack(allrows):
    start=allrows[0]['Start']
    return [[round((x[k]-(start if k=='Start' else 0))/1e6,3) if k in ('Start','Media','PTS') else x[k] for k in columns]for x in allrows]
def report(rows):
    if not rows:return []
    stable=[z for z in rows if z["Start"]-rows[0]["Start"]>110e6] or rows
    ms=[x['Media']/1e6 for x in stable]
    span=(stable[-1]['Start']-stable[0]['Start'])/1e6
    return [len(stable),round(min(ms),2),round(max(ms),2),round(span,2),round((ms[-1]-ms[0])/span,4) if span else 0,stable[-1]['NativeRate'],stable[-1]['DefaultRate'],stable[-1]['NativePaused'],round(stable[-1]['PTS']/1e6,2),stable[-1]['OverlayMS']]
def run(player,ref,fps,cycle):
    name=f"{ref}-{fps}-{cycle}"
    exe=[player,str(Path(__file__).resolve().parent/(fps+".mp4")),"2","L","seek"]
    r=subprocess.run(exe,env={**os.environ,'SPEED_METHOD':'standard','MEASURE_RUNS':ref,'DXGI_OBSERVE':'0'},capture_output=True,timeout=22)
    if r.stderr:print("warning",name,r.returncode,r.stderr.decode("utf-8","replace")[:320],flush=True)
    r.check_returncode()
    frames=json.loads(r.stdout)['frames']
    stages={str(i):report([z for z in frames if z['Stage']==i])for i in range(1,6)}
    bad=[i for i in stages if not stages[i]]
    for i,s in [('1',2),('4',2),('5',1)]:
        if stages[i] and abs(stages[i][4]-s)>=.15:bad.append(i)
    rows=[z for z in frames if z['Stage'] in (2,3,4)]
    out=dict(stages=stages,bad=bad,peak=max(x['Glyphs'] for x in frames),rows=pack(rows))
    print("seeks",name,json.dumps(out,separators=(",",":")),flush=True)
print('columns',columns,flush=True)
for n in range(12):
    for i,fps in enumerate(('30hd','60hd')):
        offset=(n+i)%3
        for player,ref in (targets[offset:]+targets[:offset])[::(-1 if n%2 else 1)]:
            run(player,ref,fps,n)
