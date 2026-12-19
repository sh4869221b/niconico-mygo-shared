"""Timing in actual released views using generated, local clips and synthetic rows."""
from pathlib import Path
import json,os,subprocess,sys
from sample import dist,stats_for
sys.stdout.reconfigure(encoding='utf-8',errors='replace')
app,platform=sys.argv[1:3]
targets=list(zip(sys.argv[3::2],sys.argv[4::2]))
assert [t[1] for t in targets]==['683b60690f7e1600faccb1fa3ec99dc32e5b8065', '5627af86202b7fd9c3cf64cb2917bcd1b4df0873', '61ff190cbaf831fc4444139bd38271692a39e1b5']
def observed(frames,events):
    # Compare only consecutive reported IDs with exactly one successful submission.
    if not events:return {'observations':0}
    from collections import Counter
    submitted=Counter(z["Last"] for z in frames if z["Last"] and z["CountHR"]==0)
    records={z['Last']:z for z in frames if z['Last']and z['CountHR']==0 and z['Submit']>=z['Start'] and 1300e6<=z['Media']<3450e6 and z['Glyph']>-1000}
    ambiguous=sum(submitted[k]!=1 for k in records)
    records={k:v for k,v in records.items() if submitted[k]==1}
    hits=[(e,records[e[3]]) for e in events if e[3] in records and e[0]>0]
    bounds=[(e[2]-e[0])/1e6 for e,_ in hits]
    delay=[(e[2]-z['Submit'])/1e6 for e,z in hits]
    pairs=[]
    motion=[]
    deltas=[]
    boundsAll=[]
    ticks=[]
    excluded=dict(gap=0,back=0,uncertain=0)
    for (e,x),(f,y) in zip(hits,hits[1:]):
        if f[3]-e[3]!=1:
            excluded['gap']+=1
            continue
        if x['Media']>y['Media']:
            excluded['back']+=1
            continue
        if f[4]>e[4]>0:
            ticks.append(f[4]-e[4])
        # Bound observation intervals separately for every adjacent ID.
        # A large uncertainty can still establish glyph movement but not timing.
        boundsAll.append([round(v,4) for v in (
            e[3],f[3],x['OverlayMS'],y['OverlayMS'],(f[0]-e[2])/1e6,(f[2]-e[0])/1e6,
            (e[2]-e[0])/1e6,(f[2]-f[0])/1e6,x["Glyph"]-y["Glyph"],x["X"]-y["X"],
            (y["Media"]-x["Media"])/1e6,(y["PTS"]-x["PTS"])/1e6,
            (y['Start']-x['Start'])/1e6,(y['Submit']-x['Submit'])/1e6,x['Requested']/1e6)])
        if max(e[2]-e[0],f[2]-f[0])>3e6:
            excluded['uncertain']+=1
            continue
        delta=(f[2]-e[2])/1e6
        speed=y['Rate']
        captions=y['OverlayMS']-x['OverlayMS']
        expected=(y['Width']+y['LabelWidth'])/4000
        dx=x['X']-y['X']
        actual=x['Glyph']-y['Glyph']
        motion.append([abs(captions-speed*delta),abs(dx-captions*expected),abs(actual-dx),abs(actual-speed*delta*expected)])
        deltas.append([round(v,4) for v in (delta,(y["Media"]-x["Media"])/1e6,captions,dx,actual,(y["PTS"]-x["PTS"])/1e6,(y["Submit"]-x["Submit"])/1e6,(y["Start"]-x["Start"])/1e6,expected,(x["Requested"])/1e6,max(e[2]-e[0],f[2]-f[0])/1e6,x["OverlayMS"],x["DisplayDelay"]/1e6,y["DisplayDelay"]/1e6,x["NowLag"]/1e6,y["NowLag"]/1e6)])
        pairs.append(((f[2]-e[2])/1e6,(y['Media']-x['Media'])/1e6,x['Glyph']-y['Glyph'],(y['PTS']-x['PTS'])/1e6,(y['Submit']-x['Submit'])/1e6,x['X']-y['X'],y['OverlayMS']-x['OverlayMS'],(f[2]-y['Start'])/1e6))
    return {'boundsAll':boundsAll,'excluded':excluded,'ambiguous':ambiguous,'deltas':deltas,'errors':[dist(x)for x in zip(*motion)],'missing':len(set(records)-{e[3]for e in events}),'observations':len(events),'attempts':events[-1][-1],'submissions':len(records),'matched':len(hits),'idStart':events[0][3],'idEnd':events[-1][3],'pollWidth':dist(bounds),'lag':dist(delay),'negative':sum(v<0 for v in delay),'ticks':dist(ticks),'pairs':len(pairs),'observed':[dist(x) for x in zip(*pairs)],'constant':[sum(z[k]==0 for z in pairs)for k in (2,3,6)],'first':events[6:8]}

def run(fps,rate,mode,variant,method):
    name=f"{app}-{ref}-{fps}-{rate}-{mode}-{variant}-{method}"
    exe=[player,str(Path(__file__).resolve().parent/(str(fps)+".mp4")),str(rate),mode,variant]
    try:
        r=subprocess.run(exe,env={**os.environ,'SPEED_METHOD':method,'DXGI_OBSERVE':'1' if variant.startswith('watch') else '0'},capture_output=True,timeout=20)
        if r.stderr:print("warning",name,r.returncode,r.stderr.decode("utf-8","replace")[:1200],flush=True)
        data=json.loads(r.stdout)
        frames=data["frames"]
        hits=[[z["Stage"],z["OverlayMS"],int(z["Media"]//1000000),z["Count"],z["Glyphs"],int(z["Built"]-z["Start"]),z["FlowHits"],z["FixedHits"],*z.get("Cost",[])] for z in frames if z["Stage"]==1 and 1300e6<=z["Media"]<4500e6]
        print("flow",name,json.dumps(hits,separators=(",",":")),flush=True)
        def report(z):
            if not z:return []
            ms=[x["Media"]/1e6 for x in z]
            span=(z[-1]["Start"]-z[0]["Start"])/1e6
            return [len(z),round(min(ms),1),round(max(ms),1),round(span,1),round((ms[-1]-ms[0])/span,3) if span>0 else 0,z[-1]["NativeRate"],z[-1]["DefaultRate"],z[-1]["NativePaused"],round(z[-1]["PTS"]/1e6,1),z[-1]["OverlayMS"]]
        state=[[r["Start"],r["Media"],r["OverlayMS"],r["PTS"],r["Requested"],r["Built"],r["Submit"],r["Last"],r["Count"],r["NativeRate"],r["DefaultRate"],int(r["NativePaused"]),int(r["Buffer"]),int(r["Seeking"]),r["NativeReady"]] for r in frames if r["Stage"]==1]
        print("events",name,json.dumps(state,separators=(",",":")),flush=True)
        stages={}
        for i in range(6):
            points=[z for z in frames if z["Stage"]==i]
            if not points:continue
            stable=[z for z in points if (z["Start"]-points[0]["Start"])>110e6]
            stages[str(i)]=report(stable or points)
        print("stage",name,json.dumps(stages,separators=(",",":")),flush=True)
        if variant!="seek":
            timed=[z for z in frames if z["Stage"]==1 and 1300e6<=z["Media"]<4500e6]
            stamps={t[0]:t[1:] for t in data["times"]or[]}
            matched=[z for z in timed if z["DrawBegin"]in stamps]
            buffers=[[a["OverlayMS"],a["GlyphCapacity"],a["Glyphs"],a["Count"],round((a["Built"]-a["Start"])/1e6,4)] for a in timed]
            print("buffer",name,json.dumps(buffers,separators=(",",":")),flush=True)
            rows=[]
            media=[]
            for x,y in zip(timed,timed[1:]):
                rows.append([round(v,4) for v in (x["OverlayMS"],x["DisplayDelay"]/1e6,x["NowLag"]/1e6,x["Requested"]/1e6,(x["Submit"]-x["Start"])/1e6,(y["Start"]-x["Start"])/1e6,(y["Submit"]-x["Submit"])/1e6,(y["Media"]-x["Media"])/1e6,y["OverlayMS"]-x["OverlayMS"],y["DisplayDelay"]/1e6,x["Interval"],x["Estimate"]/1e6,x["Period"]/1e6,y["Interval"],y["Estimate"]/1e6,x["Last"],y["Last"])])
            for x in timed:
                gpu=stamps.get(x["DrawBegin"])
                media.append([round(v,4) for v in (x["Start"]/1e6,x["Media"]/1e6,x["OverlayMS"],x["PTS"]/1e6,x["Requested"]/1e6,x["MediaWork"]/1e6,x["Built"]/1e6,x["Submit"]/1e6,x["Last"],x["Glyph"],x["Glyphs"],x["Count"],gpu[1]/1e6 if gpu else -1)])
            print("waits",name,json.dumps(rows,separators=(",",":")),flush=True)
            print("timeline",name,json.dumps(media,separators=(",",":")),flush=True)
            stats=stats_for(timed)
            costs={"frames":len(matched)}
            for j,field in enumerate(("main","gpu")):
                costs[field]=dist([stamps[z["DrawBegin"]][j]/1e6 for z in matched])
            costs["media"]=dist([z["MediaWork"]/1e6 for z in timed])
            costs["ui"]=dist([(z["Built"]-z["Start"])/1e6 for z in timed if z["Built"]>=z["Start"]])
            costs["gap"]=dist([(y["Start"]-x["Submit"])/1e6 for x,y in zip(timed,timed[1:]) if x["Submit"]>=x["Start"]])
            costs["glyphs"]=dist([z["Glyphs"]for z in timed])
            costs["padded"]=[]
            if mode in ("W","J","L","H","R","S"):
                for a,b in zip(timed,timed[1:]):
                    if 2100<=a["OverlayMS"]<4400:
                        gpu=stamps.get(a["DrawBegin"])
                        costs["padded"].append([a["OverlayMS"],a["Count"],a["Glyphs"],*[round(v/1e6,4) for v in (a["Built"]-a["Start"],a["DrawEnd"]-a["DrawBegin"],a["Submit"]-a["Start"],b["Start"]-a["Start"],b["Submit"]-a["Submit"],gpu[1] if gpu else -1e6,a["MediaWork"],b["Media"]-a["Media"],b["PTS"]-a["PTS"])]])
            costs["bands"]={}
            for low,high in [(1300,2100),(2100,3100),(3100,4450)]:
                segment=[z for z in matched if low<=z["OverlayMS"]<high]
                if segment:costs["bands"][str(low)]=[len(segment),dist([z["Glyphs"] for z in segment])[1],dist([stamps[z["DrawBegin"]][1]/1e6 for z in segment])[1]]
            print("phase",name,json.dumps(costs,separators=(",",":")),flush=True)
            stats["warp"]=list(set(z["Software"] for z in timed if z["ReturnQPC"]>0))
            changes=[]
            for j in range(1,len(timed)-1):
                a,z,q=timed[j-1:j+2]
                if z['Count']-a['Count']>=30:
                    changes.append([z['Count'],z['OverlayMS'],round((z['Built']-z['Start'])/1e6,3),round((z['DrawEnd']-z['DrawBegin'])/1e6,3),round((q['Start']-z['Start'])/1e6,3),round((z['Submit']-z['Start'])/1e6,3)])
            print("entry",name,json.dumps({"jump":changes},separators=(",",":")),flush=True)
            valid=[z for z in timed if z['ReturnQPC']>=z['CallingQPC']>0]
            if valid:
                perf=dict(calls=len(valid),interval0=sum(z['Interval']==0 for z in valid),period=dist([z['Period']/1e6 for z in valid]),estimate=dist([z['Estimate']/1e6 for z in valid]),present=dist([(z['ReturnQPC']-z['CallingQPC'])*1000/z['Freq'] for z in valid]),counts=[(z["Last"],z["Shown"],z["Refresh"],z["Sync"],z["QPC"],z["StatsHR"])for z in (*valid[:2],*valid[-2:])],spent=dist([(z["Submit"]-z["Built"])/1e6 for z in valid]),endgap=dist([(y["Start"]-x["Submit"])/1e6 for x,y in zip(valid,valid[1:])]))
                perf["draw"]=dist([(z["DrawEnd"]-z["DrawBegin"])/1e6 for z in valid]);perf["wait"]=dist([(z["Submit"]-z["DrawEnd"])/1e6 for z in valid]);perf["buildToDraw"]=dist([(z["DrawBegin"]-z["Built"])/1e6 for z in valid])
                print("render",name,json.dumps(perf,separators=(",",":")),flush=True)
            print("observed",name,json.dumps(observed(frames,data["stats"]),separators=(",",":")),flush=True)
            stats["clockVsOverlay"]=dist([z["Media"]/1e6-z["OverlayMS"] for z in timed])
            stats["stamps"]=dist([(b["OverlayMS"]-a["OverlayMS"])for a,b in zip(timed,timed[1:])])
            print("result",name,json.dumps(stats,separators=(",",":")),flush=True)
        if not frames or r.returncode!=0:return False
        if variant=="seek":
            if not all(k in stages for k in ("1","2","3","4","5")):return False
            return abs(stages["4"][4]-2)<0.15 and abs(stages["5"][4]-1)<0.15
        return stats["frames"]>2 and abs(stages["1"][4]-rate)<0.15
    except Exception as e:
        print("error",name,str(e),flush=True)
        return False
def compare(fps,rate,mode,variant,reverse,offset=0):
    global player,ref
    for player,ref in (targets[offset:]+targets[:offset])[::(-1 if reverse else 1)]:
        if not run(fps,rate,mode,variant,"standard"):errors.append((ref,fps,rate,mode,variant))


errors=[]
for cycle in range(12):
    cases=[("Q","watch"),("Q","quiet"),("H","watch"),("L","watch")]
    cut=cycle % len(cases)
    for i,(kind,method) in enumerate(cases[cut:]+cases[:cut]):
        j=cases.index((kind,method))
        compare("60hd",2,kind,method+str(cycle),((cycle//3+j)%2==1),(cycle+j)%3)
if errors:print("diagnosis errors",json.dumps(errors),flush=True);sys.exit(2)
