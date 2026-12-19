"""Collect only synthetic clip measurements. No clock or presentation fallback."""
import json,math,os,statistics as stats,sys,subprocess,pathlib,collections
if __name__=='__main__':target,tag=sys.argv[1:3]
p=pathlib.Path(__file__).resolve().parent
def pct(v,f):
    if not v:return None
    return round(sorted(v)[max(math.ceil(f*len(v))-1,0)],3)
def dist(v):
    return [pct(v,q) for q in [.05,.50,.95,1.0]]
def dif(data,key,scale=1):
    return [(b[key]-a[key])*scale for a,b in zip(data,data[1:])]
def stats_for(data):
    data=[d for d in data if 500e6<=d['Media']<5500e6 and not d['Buffer']]
    if len(data)<2:return {'frames':len(data)}
    stats={"frames":len(data),"Hz":data[0]['Hz'],"rate":data[0]['Rate'],"request":dist([z['Requested']/1e6 for z in data]),"interval":dist(dif(data,'Start',1e-6)),"peak":max(z['Count'] for z in data)}
    for name in ['Built','Submit']:
        work=[d for d in data if d[name]>d['Start']]
        stats[name]=dist([(z[name]-z['Start'])/1e6 for z in work])
        stats[name+'Interval']=dist(dif(work,name,1e-6))
    stats["over16"]=sum(z['Built']-z['Start']>16_666_666 for z in data)
    stats["over8"]=sum(z['Built']-z['Start']>8_333_333 for z in data)
    stats["media"]=dist(dif(data,'Media',1e-6))
    stats["pts"]=dist(dif(data,'PTS',1e-6))
    stats["clockVsPTS"]=dist([(z['Media']-z['PTS'])/1e6 for z in data if z['PTS']>=0])
    stats["stalls"]=sum(d<=0 for d in dif(data,'Media'))
    def mark(name,frames):
        pairs=[(a,b) for a,b in zip(frames,frames[1:]) if a['Media']//4_000_000_000==b['Media']//4_000_000_000 and a['Media']%4_000_000_000>=300_000_000 and b['Media']%4_000_000_000<3_600_000_000 and a['Glyph']>-1000 and b['Glyph']>-1000]
        x=[a['X']-b['X'] for a,b in pairs]
        g=[a['Glyph']-b['Glyph'] for a,b in pairs]
        stats[name]=[len(x),dist(x),dist(g),sum(v==0 for v in g)]
    mark("all",data)
    sub={d['Last']:d for d in data if d['Last'] and not d['CountHR']}
    seen={}
    for d in data:
        if d['StatsHR']==0 and d['Shown'] in sub and d['Refresh']>0:seen[d['Shown']]=d['Refresh']
    stats['dxgi']=[len(sub),len(seen),list(set((z["CountHR"],z["StatsHR"]) for z in data))]
    if len(seen)>1:
        a=list(seen.values())
        stats['screenTicks']=dist([y-x for x,y in zip(a,a[1:])])
        stats['screenGaps']=sum(y>x+1 for x,y in zip(a,a[1:]))
        mark("screen",[sub[i] for i in seen])
    return stats
def run(fps,mode,rate,repeat=1):
    key=tag+"-"+str(fps)+"-"+mode+"-"+str(rate)+"-"+str(repeat)
    try:
        r=subprocess.run([target,str(p/(str(fps)+'.mp4')),str(rate),mode],capture_output=True,timeout=25)
        if r.stderr: print('note',key,r.stderr.decode('utf-8',errors='replace')[-750:],flush=True)
        data=json.loads(r.stdout)
        print("result",key,json.dumps(stats_for(data),separators=(',',':')),flush=True)
        if data:
            samples=[(z['Start'],z['Media'],z['PTS'],z['X'],z['Glyph'],z['Requested'],z['Built'],z['Submit'],z['Last'],z['Shown'],z['Refresh']) for z in data if z["Media"]>500_000_000]
            print("trace",key,json.dumps(samples[:8],separators=(',',':')),flush=True)
    except Exception as e: print("unavailable",key,str(e),flush=True)
if __name__=='__main__':
  for fps in (30,60):
    for mode in ("L","H"):
        for rate in (2,1):run(fps,mode,rate)
    run(fps,"X",2)
