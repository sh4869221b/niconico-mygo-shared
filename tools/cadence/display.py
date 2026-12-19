"""Match only the generated clip player's own DXGI calls to its display events."""
import collections,csv,json,math,os,pathlib,statistics,subprocess,sys
from pathlib import Path
from sample import dist,stats_for
sys.stdout.reconfigure(encoding="utf-8",errors="replace")
target,tag,tool=sys.argv[1:4]
p=Path(__file__).resolve().parent
def val(x):
    try:return float(x)
    except:return 0.0
def measure(key,raw,points):
    if not raw:
        print("monitor-no-data",key)
        return
    records=[{k.lower().strip():v for k,v in row.items()} for row in raw]
    for r in records:
        if "timeinqpc" in r:r["qpctime"]=r["timeinqpc"]
    if not any(val(r.get("qpctime"))>0 for r in records):
        print("monitor-missing-clock",key,list(records[0].keys()),flush=True)
        return
    app=[z for z in points if z["ReturnQPC"]>=z["CallingQPC"]>0 and 1300e6<=z["Media"]<4500e6]
    matched=[]
    for z in app:
        hits=[r for r in records if z["CallingQPC"]<=val(r.get("qpctime"))<=z["ReturnQPC"]]
        if len(hits)==1:matched.append((z,hits[0]))
    visible=[(z,r) for z,r in matched if r.get('dropped')=='0' and val(r.get('msuntildisplayed'))>0]
    deltas=[val(r.get('msbetweendisplaychange')) for _,r in visible if val(r.get('msbetweendisplaychange'))>0]
    def display(t,r):
        return val(r['qpctime'])*1000/t['Freq']+val(r['msuntildisplayed'])
    samples=[]
    for (a,src),(b,dst) in zip(visible,visible[1:]):
        duration=display(b,dst)-display(a,src)
        if duration<=0 or abs(duration-val(dst.get("msbetweendisplaychange")))>0.25: continue
        if (a["Media"]-1_000_000_000)//4_000_000_000!=(b["Media"]-1_000_000_000)//4_000_000_000:continue
        if (a['Media']-1_000_000_000)%4_000_000_000<300_000_000 or (b['Media']-1_000_000_000)%4_000_000_000>3_600_000_000 or a['Glyph']<-1000 or b['Glyph']<-1000:continue
        samples.append((duration,(b["Media"]-a["Media"])*1e-6,a["X"]-b["X"],a["Glyph"]-b["Glyph"],(b['PTS']-a['PTS'])*1e-6))
    stats={"captured":len(records),"requested":len(app),"matched":len(matched),"dropped":sum(r.get('dropped')=='1' for _,r in matched),"displayed":len(visible),"mode":list(collections.Counter(r.get("presentmode") for _,r in matched).items()),"interval":dist(deltas),"valid":len(samples)}
    if samples:
        stats["framePairs"]=[dist(list(els)) for els in zip(*samples)]
        stats["still"]=[sum(s[k]==0 for s in samples)for k in (1,3,4)]
        stats["mediaJitter"]=dist([abs(s[1]-s[0]*app[0]['Rate']) for s in samples])
    print("display",key,json.dumps(stats,separators=(',',':')),flush=True)
    if not visible:print("diagnostic",key,list(records[0].keys()),[(r.get("qpctime"),r.get("dropped"),r.get("msuntildisplayed"),r.get("msbetweendisplaychange"))for r in records[:3]],[(z['CallingQPC'],z['ReturnQPC'])for z in app[:3]],flush=True)
def run(fps,mode,rate):
    key=tag+"-"+str(fps)+"-"+mode+"-"+str(rate)
    file=p.parent.parent/(key+'.csv')
    exe=Path(target)
    with file.open("wb") as csvout:
        mon=subprocess.Popen([tool,"--process_name",exe.name,"--v1_metrics","--qpc_time","--output_stdout","--session_name","SharedOverlay"+str(os.getpid()),"--no_track_input","--no_console_stats","--timed","10","--terminate_after_timed","--terminate_on_proc_exit"],stdout=csvout,stderr=subprocess.PIPE)
        try:mon.wait(timeout=1.0)
        except subprocess.TimeoutExpired:pass
        app=subprocess.Popen([target,str(p/(str(fps)+'.mp4')),str(rate),mode,"later"],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        try:out,err=app.communicate(timeout=19)
        except subprocess.TimeoutExpired:
            app.kill()
            out,err=app.communicate()
        try:_,errors=mon.communicate(timeout=12)
        except subprocess.TimeoutExpired:
            mon.kill()
            _,errors=mon.communicate()
    if errors or err or mon.returncode:
        print("probe-status",key,app.returncode,mon.returncode,(errors+err)[-500:].decode('utf-8',errors='replace'),flush=True)
    blob=file.read_bytes()
    lines=blob.decode("utf-16" if blob.startswith((b'\xff\xfe',b'\xfe\xff')) else 'utf-8-sig',errors='replace').splitlines()
    skip=next((i for i,t in enumerate(lines) if "ProcessID" in t),0)
    raw=[x for x in csv.DictReader(lines[skip:]) if x.get('ProcessID')==str(app.pid)]
    print("capture",key,"exit",mon.returncode,"lines",len(lines),"rows",len(raw),"header",lines[skip][:650] if lines else "none",flush=True)
    points=json.loads(out) if out else []
    points=[row for row in points if row["Media"]>=1300000000 and row["Rate"]==rate]
    print("result",key,json.dumps(stats_for(points),separators=(',',':')),flush=True)
    measure(key,raw,points)
    return bool(raw)
for fps in (30,60):
    for mode in ("L","H"):
        for rate in (2,1):
            if not run(fps,mode,rate):sys.exit(0)
