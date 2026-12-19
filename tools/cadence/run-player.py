"""Timing in actual released views using generated, local clips and synthetic rows."""
from pathlib import Path
import json,os,subprocess,sys
from sample import dist,stats_for
sys.stdout.reconfigure(encoding='utf-8',errors='replace')
player,app,ref,platform=sys.argv[1:5]
def run(fps,rate,mode,variant,method):
    name=f"{app}-{ref}-{fps}-{rate}-{mode}-{variant}-{method}"
    exe=[player,str(Path(__file__).resolve().parent/(str(fps)+".mp4")),str(rate),mode,variant]
    try:
        r=subprocess.run(exe,env={**os.environ,'SPEED_METHOD':method},capture_output=True,timeout=20)
        if r.stderr:print("warning",name,r.returncode,r.stderr.decode("utf-8","replace")[:1200],flush=True)
        frames=json.loads(r.stdout)
        def report(z):
            if not z:return []
            ms=[x["Media"]/1e6 for x in z]
            span=(z[-1]["Start"]-z[0]["Start"])/1e6
            return [len(z),round(min(ms),1),round(max(ms),1),round(span,1),round((ms[-1]-ms[0])/span,3) if span>0 else 0,z[-1]["NativeRate"],z[-1]["DefaultRate"],z[-1]["NativePaused"],round(z[-1]["PTS"]/1e6,1),z[-1]["OverlayMS"]]
        stages={}
        for i in range(6):
            points=[z for z in frames if z["Stage"]==i]
            if not points:continue
            stable=[z for z in points if (z["Start"]-points[0]["Start"])>110e6]
            stages[str(i)]=report(stable or points)
        print("stage",name,json.dumps(stages,separators=(",",":")),flush=True)
        if variant!="seek":
            timed=[z for z in frames if z["Stage"]==1 and 1300e6<=z["Media"]<4500e6]
            stats=stats_for(timed)
            stats["clockVsOverlay"]=dist([z["Media"]/1e6-z["OverlayMS"] for z in timed])
            stats["stamps"]=dist([(b["OverlayMS"]-a["OverlayMS"])for a,b in zip(timed,timed[1:])])
            print("result",name,json.dumps(stats,separators=(",",":")),flush=True)
        return bool(frames)
    except Exception as e:
        print("error",name,str(e),flush=True)
        return False
methods=["candidate"]
for method in methods:
    for fps in (30,60):
        for mode in ("L","H"):
            for rate in (1,2):
                if not run(fps,rate,mode,"run",method):sys.exit(2)
    run("30a",2,"L","seek",method)
    run("30",2,"H","seek",method)
    run("30a",1.5,"L","seek",method)
    run("60",0.75,"L","seek",method)
