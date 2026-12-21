"""Compare actual player view code. DXGI reports cannot establish panel scan-out."""
import http.server, itertools, json, math, os, statistics, subprocess, sys, threading
from pathlib import Path

here=Path(__file__).resolve().parent
app,before,after=sys.argv[1:4]
def dist(vals):
    vals=sorted(vals)
    if not vals:return None
    return [round(x,3) for x in (statistics.mean(vals),vals[math.ceil(.95*len(vals))-1],vals[math.ceil(.99*len(vals))-1])]
def adjacent(xs):
    return zip(xs,xs[1:])
def summary(data,fps):
    rows=[z for z in data["frames"] if z["Built"] and z["Stage"]==1 and 1100e6<=z["Media"]<4200e6]
    if len(rows)<3:raise RuntimeError("Insufficient playback data")
    a,b=rows[0],rows[-1]
    span=(b["Built"]-a["Built"])/1e9
    present=[z for z in rows if z["Submit"] and z["CountHR"]==0 and z["Last"]]
    submitted=set(z["Last"] for z in present)
    seen=[s for s in data["stats"] or [] if s[3] in submitted]
    def per(key):return round((b[key]-a[key])/span,2)
    def times(key,frames):return dist((y[key]-x[key])/1e6 for x,y in adjacent(frames))
    moves=[a]+[y for x,y in adjacent(rows) if x["OverlayMS"]!=y["OverlayMS"]]
    same=[(x,y) for x,y in adjacent(rows) if min(x["X"],y["X"])>-1000 and x["LabelWidth"]==y["LabelWidth"] and x["OverlayMS"]<3450 and y["OverlayMS"]<3450]
    gpu=[z[2]/1e6 for z in data["times"] or [] if a["Built"]<=z[0]<=b["Built"]]
    valid=[z for z in rows if z["PTS"]>0]
    return dict(
        Hz=a["Hz"],W=a["Width"],warp=a["Software"],span=round(span,3),rate=round((b["Media"]-a["Media"])/span/1e9,3),
        peak=max(z["Count"] for z in rows),paintOnly=sum(z["Repaint"] for z in rows),
        perSec={**{k:per(k) for k in ["Asks","Layer","Pulls","Attempts","Transfers"]},
          "coord":round((len(moves)-1)/span,2),"present":round(max(0,len(present)-1)/span,2)},
        positionLagMs=dist(abs(z["Media"]/1e6-z["OverlayMS"]) for z in rows),
        PTSlagMs=dist(abs(z["Media"]-z["PTS"])/1e6 for z in valid),
        coordMs=times("Built",moves),paintMs=times("Built",rows),presentMs=times("Submit",present),
        repeats=len(rows)-len(moves),stepPx=dist(x["X"]-y["X"] for x,y in same),
        stepErrorPx=dist(abs(x["X"]-y["X"]-(y["OverlayMS"]-x["OverlayMS"])*(x["Width"]+x["LabelWidth"])/4000) for x,y in same),
        pollSeen=len(seen),pollIntervalMs=dist((y[2]-x[2])/1e6 for x,y in adjacent(seen)),pollUncertaintyMs=dist((x[2]-x[0])/1e6 for x in seen if x[0]>0),
        unobserved=len(submitted)-len(seen),refreshGaps=sum(max(0,y[4]-x[4]-1) for x,y in adjacent(seen) if x[4] and y[4]),
        PTSSkips=sum(max(0,round((y["PTS"]-x["PTS"])*fps/1e9)-1) for x,y in adjacent(valid)),
        cpuCorePct=round((b["CPU"]-a["CPU"])/span/1e7,2) if a["CPU"]>=0 else None,
        workingMiB=dist(z["Memory"]/1048576 for z in rows if z["Memory"]>0),
        gpuMs=dist(gpu),gpuSamples=len(gpu),gpuDrawPct=round(sum(gpu)/span/10,2) if gpu else None,
        paintOnlyPulls=sum(y["Pulls"]-x["Pulls"] for x,y in adjacent(rows) if y["Repaint"]),
        paintOnlyTransfers=sum(y["Attempts"]-x["Attempts"] for x,y in adjacent(rows) if y["Repaint"]))
def invoke(exe,key,source,rate,density,mode,cap=0):
    args=[exe,str(source),str(rate),density,mode]
    r=subprocess.run(args,capture_output=True,timeout=35,env={**os.environ,"DANMAKU_LIMIT":str(cap),"DXGI_OBSERVE":"1"})
    if r.returncode or not r.stdout:raise RuntimeError(r.stderr.decode(errors="replace")[:400])
    data=json.loads(r.stdout)
    if os.environ.get("CYCLE_REPORT"):
        directory=Path(os.environ["CYCLE_REPORT"])
        directory.mkdir(parents=True,exist_ok=True)
        (directory/(key+".json")).write_bytes(r.stdout)
    return data
def emit(key,row):
    print("cycle",key,json.dumps(row,separators=(",",":")),flush=True)
def label(exe):return "public" if exe==before else "candidate"
def stream(exe,rate):
    parts={"/"+f.name:f.read_bytes() for f in (here/"hls").iterdir() if f.suffix in (".ts",".m3u8")}
    delayed=threading.Event()
    resume=threading.Event()
    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self,*args):pass
        def do_GET(self):self.reply(True)
        def do_HEAD(self):self.reply(False)
        def reply(self,send):
            path=self.path.split("?",1)[0]
            if path not in parts:return self.send_error(404)
            playlist=path.endswith(".m3u8")
            if send and not playlist and int(path[5:7])>=5:
                delayed.set()
                if not resume.wait(12):return self.send_error(503)
            self.send_response(200)
            self.send_header("Content-Type","application/vnd.apple.mpegurl" if playlist else "video/mp2t")
            self.send_header("Content-Length",str(len(parts[path])))
            self.send_header("Cache-Control","no-store")
            self.end_headers()
            if send:
                try:self.wfile.write(parts[path])
                except (BrokenPipeError,ConnectionResetError,ConnectionAbortedError):pass
    key=f"d-{label(exe)}-hls-{rate}"
    with http.server.ThreadingHTTPServer(("127.0.0.1",0),Handler) as h:
        def release():
            if delayed.wait(12):
                resume.wait(8.5)
                resume.set()
        threading.Thread(target=release,daemon=True).start()
        threading.Thread(target=h.serve_forever,daemon=True).start()
        try:data=invoke(exe,key,"http://127.0.0.1:%d/index.m3u8"%h.server_port,rate,"H","stream")
        finally:resume.set();h.shutdown()
    rows=[z for z in data["frames"] if z["Stage"]==1]
    waiting=[z for z in rows if z["Buffer"]]
    done=[z for z in rows if z["Media"]>7400e6]
    if not rows:
        emit(key, dict(gate=delayed.is_set(),error="did not reach play stage"))
        return False
    emit(key,dict(gate=delayed.is_set(),buffer=len(waiting),firstMS=rows[0]["Built"]/1e6,finalMs=rows[-1]["Media"]/1e6,
                  maxFreeze=max((g[-1]["Built"]-g[0]["Built"] for _,group in itertools.groupby(rows,lambda z:z["Media"]//10_000_000) if (g:=list(group))),default=0)/1e6,
                  bufferAsks=sum(b["Layer"]-a["Layer"] for a,b in adjacent(rows) if a["Buffer"] and b["Buffer"]),
                  resumed=len(done),late=sum(z["Buffer"] for z in done),
                  syncMs=dist(abs(z["OverlayMS"]-z["Media"]/1e6) for z in done)))
    return delayed.is_set() and bool(waiting) and bool(done) and not any(z["Buffer"] for z in done)

ok=True
for i,(fps,rate,density) in enumerate(itertools.product([30,60],[1,2],["L","H"])):
    for exe in ([before,after] if (i+i//2+i//4)%2==0 else [after,before]):
        key=f"{app}-{label(exe)}-{fps}-{rate}-{density}"
        row=summary(invoke(exe,key,here/f"{fps}hd.mp4",rate,density,"play"),fps)
        emit(key,row)
        ok=ok and row["paintOnlyPulls"]==0 and row["paintOnlyTransfers"]==0 and abs(row["rate"]-rate)<.15 and row["peak"]>0
for rate in (1,2):
    key=f"{app}-cap30-60-{rate}-L"
    row=summary(invoke(after,key,here/"60hd.mp4",rate,"L","play",30),60)
    emit(key,row)
    ok=ok and 0<row["perSec"]["coord"]<31
    for exe in [before,after]:
        key=f"{app}-{label(exe)}-seek-{rate}"
        rows=invoke(exe,key,here/"60hd.mp4",rate,"L","seek")["frames"]
        paused=[z for z in rows if z["Stage"]==2]
        emit(key,dict(pauseCount=len(paused),motion=len(set(z["OverlayMS"] for z in paused)),pauseRequests=paused[-1]["Layer"]-paused[0]["Layer"] if paused else None,
                      finalMs=rows[-1]["Media"]/1e6,stage=rows[-1]["Stage"]))
        ok=ok and rows[-1]["Stage"]==5 and bool(paused)
        if app=="d":ok=stream(exe,rate) and ok
if not ok:sys.exit("Inspect rates or incomplete transitions")
