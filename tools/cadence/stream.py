"""A local HLS fixture for the native Desktop route. No external requests."""
import time,sys,threading,subprocess,os,json,http.server,pathlib
from sample import dist
root=pathlib.Path(__file__).with_name("hls")
parts={"/"+p.name:p.read_bytes() for p in root.iterdir() if p.suffix in (".ts",".m3u8")}
assert len(parts)==13
app,platform=sys.argv[1:3]
targets=list(zip(sys.argv[3::2],sys.argv[4::2]))
assert app=="d" and len(targets)==2 and len(targets[0][1])==40 and len(targets[1][1])==40
class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_HEAD(self):self.reply(False)
    def do_GET(self):self.reply(True)
    def reply(self,send):
        path=self.path.split("?",1)[0]
        if path not in parts:return self.send_error(404)
        playlist=path.endswith(".m3u8")
        if send and not playlist and int(path[5:7])>=5:
            self.server.start_gate.set()
            if not self.server.resume.wait(9):return self.send_error(503)
        self.send_response(200)
        self.send_header("Content-Type","application/vnd.apple.mpegurl" if playlist else "video/mp2t")
        self.send_header("Content-Length",str(len(parts[path])))
        self.send_header("Cache-Control","no-store")
        self.end_headers()
        if send:
            try:self.wfile.write(parts[path])
            except (BrokenPipeError,ConnectionResetError,ConnectionAbortedError):pass

def run(exe,ref,rate,method):
    with http.server.ThreadingHTTPServer(("127.0.0.1",0),Handler) as h:
        h.start_gate,h.resume=threading.Event(),threading.Event()
        t=threading.Thread(target=h.serve_forever,daemon=True)
        t.start()
        now=time.monotonic()
        try:
            url="http://127.0.0.1:%d/index.m3u8"%h.server_port
            child=subprocess.Popen([exe,url,str(rate),"M",method],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
            reached=h.start_gate.wait(9)
            gated=time.monotonic()-now
            if reached:h.resume.wait((7.4,6.5,7.9,7.2)[cycle] if rate==1 else (5.3,5.1,5.6,5.25)[cycle])
            released=time.monotonic()-now
            h.resume.set()
            out,err=child.communicate(timeout=27)
        finally:
            h.resume.set()
            h.shutdown()
            t.join()
    if err:print("warning",ref,err.decode("utf-8",errors="replace")[:260])
    data=json.loads(out)
    rows=[z for z in data["frames"] if z["Stage"]==1]
    def span(segment):
        if not segment:return []
        a,b=segment[0],segment[-1]
        dt=(b["Start"]-a["Start"])/1e6
        dm=(b["Media"]-a["Media"])/1e6
        return [len(segment),round(dt,1),round(a["Media"]/1e6,1),round(b["Media"]/1e6,1),a["OverlayMS"],b["OverlayMS"],round(dm/dt,3) if dt else 0,round((b["PTS"]-a["PTS"])/1e6,1),max(abs(z["OverlayMS"]-z["Media"]/1e6) for z in segment),round(a["Start"]/1e6,1),round(b["Start"]/1e6,1)]
    def intervals(check):
        parts=[]
        for a,b in zip(rows,rows[1:]):
            if not check(a,b):continue
            if not parts or parts[-1][-1] is not a:parts.append([a])
            parts[-1].append(b)
        return [span(xs) for xs in parts if xs[-1]["Start"]-xs[0]["Start"]>200e6]
    # Separate an actual clock stall from the engine's waiting flag.
    held=intervals(lambda a,b:abs(b["Media"]-a["Media"])<1000000)
    marked=intervals(lambda a,b:a["Buffer"] and b["Buffer"])
    marks=[z for z in data["marks"] if z[1] in (5,8,9,10,11,12,13,14,15,16,17,19,1005,1006,1007,1009)]
    timed=[z for z in rows if z["Media"]>=6400e6]
    states=[]
    for z in rows:
        ready=[z["NativeReady"]%65536,z["Buffer"],z["NativePaused"],z["Seeking"]]
        if not states or states[-1][2:]!=ready:
            states.append([round(z["Start"]/1e6),round(z["Media"]/1e6),*ready])
    edge=[]
    stops=[z for z in marks if z[1]==15]
    if stops:
        start=stops[-1][0]
        edge=[[round(z["Start"]/1e6),round(z["PTS"]/1e6),round(z["Media"]/1e6),int(z["Buffer"])] for a,z in zip(rows,rows[1:]) if z["Start"]>=(start-80)*1e6 and (a["PTS"]!=z["PTS"] or a["Buffer"]!=z["Buffer"])][:10]
    early=sum(1 for span in held for z in rows if span[-2]*1e6+120e6 < z["Start"] < span[-1]*1e6-40e6 and not z["Buffer"] and any(m[1]==12 and m[0]*1e6+150e6<z["Start"] for m in marks))
    final=sum(v["Buffer"] for v in timed if v["Media"]>7400e6)
    residual=0
    if held and marked:
        at=held[0][-1]
        residual=round(marked[-1][-1]-at,1)
    report=dict(residual=residual,final=final,edge=edge,early=early,server=[reached,round(gated,3),round(released,3)],count=len(rows),marks=marks,hold=held,marked=marked,states=states[:35],after=span(timed),late=sum(v["Buffer"] for v in timed if v["Media"]>6400e6),afterReady=sorted(set(v["NativeReady"]%65536 for v in timed)))
    print("stream",ref+"-"+str(rate)+"-"+str(cycle)+"-"+method,json.dumps(report,separators=(',',':')),flush=True)
    return child.returncode==0 and len(timed)>3 and rows[-1]["Media"]>=8200e6 and reached
status=True
for cycle in range(4):
    for rate in ((1,) if platform=="X64" else (2,)):
        variants=[(*targets[1],"late"),(*targets[1],"early")]

        for exe,ref,method in variants[cycle%len(variants):]+variants[:cycle%len(variants)]:
            status=run(exe,ref,rate,method) and status
if not status:sys.exit(1)
