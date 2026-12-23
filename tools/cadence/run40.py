"""NucBox only. Log aggregates in JSONL. Stop at user input or concurrent playback."""
from pathlib import Path
import ctypes,sys,subprocess,json,os,statistics as st,math,time
root=Path.cwd()
here=Path(__file__).resolve().parent
class Last(ctypes.Structure):
    _fields_=[('cbSize',ctypes.c_uint32),('dwTime',ctypes.c_uint32)]
def idle():
    i=Last(ctypes.sizeof(Last),0)
    if not ctypes.windll.user32.GetLastInputInfo(ctypes.byref(i)):raise RuntimeError('Cannot check idle session')
    return ((ctypes.windll.kernel32.GetTickCount()-i.dwTime)&0xffffffff)/1000
last_check=0
def guard():
    global last_check
    if idle()<180:raise SystemExit('Stop: input activity')
    if time.monotonic()-last_check>1:
        s=subprocess.check_output(['tasklist','/fo','csv','/nh'],creationflags=subprocess.CREATE_NO_WINDOW).lower()
        if any(name in s for name in (b'niconeon',b'niconicodesktop',b'shift.exe',b'shift-',b'probe40.exe',b'yakuori',b'ffmpeg.exe',b'presentmon.exe',b'mygo.exe',b'"go.exe"',b'"compile.exe"',b'"bench.exe"')):raise SystemExit('Stop: concurrent application')
        last_check=time.monotonic()
def q(xs,p=.5):
    if not xs:return None
    return round((st.median(xs) if p==.5 else sorted(xs)[math.ceil(p*len(xs))-1]),4)
def adjacent(rows):return zip(rows,rows[1:])
def dist(xs):
    if not xs:return [None]*6
    return [q(xs,p) for p in (.5,.95,.99,1)]+[round(100*sum(x>1000/60 for x in xs)/len(xs),2),round(st.mean(xs),4)]
def stats(data):
    frames=[x for x in data["frames"] if x['Submit'] and not x['CountHR'] and x['Last']]
    if not frames or frames[-1]['Software']: raise RuntimeError('Require hardware DXGI')
    r=[x for x in frames if x['Stage']==1 and 1100e6<=x['Media']<3800e6]
    if len(r)<3:raise RuntimeError('No sustained playback '+str((len(frames),frames[-1]['Stage'],frames[-1]['Media'],len(r))))
    a,b=r[0],r[-1]
    dt=b['Submit']-a['Submit']
    gpu=[t[2]/1e6 for t in data['times'] or [] if a['Submit']<=t[0]<=b['Submit']]
    valid=[z for z in r if z['PTS']>0]
    stage=lambda k:[x for x in frames if x['Stage']==k]
    moves=[a]+[y for x,y in adjacent(r) if x['OverlayMS']!=y['OverlayMS']]
    delta=lambda rows,key:dist([(y[key]-x[key])/1e6 for x,y in adjacent(rows)])
    starts=[x for x in frames if x['Count']]
    first=starts[0] if starts else frames[0]
    def elapsed(k,lo,hi):
        before=stage(k-1)
        after=[x for x in stage(k) if lo*1e6<=x['PTS']<=hi*1e6]
        return round((after[0]['Submit']-before[-1]['Start'])/1e6,2) if after and before else None
    s5=stage(5)
    lastPause=stage(2)[-1] if stage(2) else dict(Media=0,Count=-1,Built=0,Start=0)
    prior=stage(1)[-1]
    return dict(pauseMS=lastPause["Media"]/1e6,pauseCount=lastPause["Count"],boundaryMS=prior["Media"]/1e6,boundaryCount=prior["Count"],pauseFrames=len(stage(2)),lastWork=(lastPause["Built"]-lastPause["Start"])/1e6,window=next(([x["WindowW"],x["WindowH"]] for x in r if x["WindowW"]>0),[None,None]),width=a['Width'],hz=a['Hz'],start=frames[0]['Submit']/1e6,first=first['Submit']/1e6,firstWork=(first['Built']-first['Start'])/1e6,firstCount=first['Count'],peak=max(z['Count'] for z in frames),firstStage=first['Work'],firstAtlas=first['Atlas'],allStage=frames[-1]['Work'],atlas=frames[-1]['Atlas'],mediaMs=sum(z['MediaWork'] for z in r)/1e6,transferMs=(b['Transfer']-a['Transfer'])/1e6,sec=dt/1e9,rate=(b['Media']-a['Media'])/dt,frames=len(r),submit=dist([(b1["ReturnQPC"]-a1["ReturnQPC"])*1000/a1["Freq"] for a1,b1 in adjacent(r)]),rendered=b["MF"][0]-a["MF"][0] if a["MF"][0]>=0 else None,dropped=b["MF"][1]-a["MF"][1] if a["MF"][1]>=0 else None,mf=b["MF"],above25=100*sum((u["ReturnQPC"]-t["ReturnQPC"])*1000>25*t["Freq"] for t,u in adjacent(r))/(len(r)-1),coord=delta(moves,'Built'),work=dist([(x['Built']-x['Start'])/1e6 for x in r if not x['Repaint']]),gpu=dist(gpu),gpuPct=100*sum(gpu)*1e6/dt if gpu else None,cpu=100*(b['CPU']-a['CPU'])/dt,peakMiB=max(x['Memory'] for x in frames)/1048576,alloc=data['alloc'],lag=q([abs(x['Media']/1e6-x['OverlayMS']) for x in r if x['Count']],.99),skips=sum(max(0,round((y['PTS']-x['PTS'])*60/1e9)-1) for x,y in adjacent(valid)),transfers=b['Transfers']-a['Transfers'],pause=sum(y['Layer']-x['Layer'] for x,y in adjacent(stage(2))),rateDuration=b["Media"]-a["Media"],forward=elapsed(3,5400,5900),back=elapsed(4,1250,1650),replay=delta(s5,'Submit'),end=frames[-1]['Stage'])
def sample(build,app,kind,width,rate,mode):
    guard()
    cwd=root/(build+'-'+app)
    profile=root/'profile'
    profile.mkdir(exist_ok=True)
    env={**os.environ,'APPDATA':str(profile),'LOCALAPPDATA':str(profile),'SAMPLE':str(root/'sample.json'),'DXGI_OBSERVE':'0'}
    if mode=='profile':env['CPU_PROFILE']=str(root/(build+'.pprof'))
    cmd=[cwd/'probe40.exe',here/'60hd.mp4',str(rate),kind,mode,str(width)]
    if build in ('side','orig','prev','early'): cmd[1]=cwd/(kind+'.mp4')
    with subprocess.Popen(cmd,env=env,cwd=cwd,stdout=subprocess.PIPE,stderr=subprocess.PIPE,creationflags=subprocess.CREATE_NO_WINDOW) as p:
        start=time.monotonic()
        while True:
            try:
                out,err=p.communicate(timeout=.4);break
            except subprocess.TimeoutExpired:
                if idle()<180 or time.monotonic()-start>40:
                    p.kill();p.communicate();raise SystemExit('User active or timeout')
    if idle()<180:raise SystemExit('Stop: input during playback')
    if build=='trace': print(err.decode('utf8',errors='replace')[:900],flush=True)
    if p.returncode or not out:raise RuntimeError((p.returncode,err[:500]))
    if mode=='profile':return {}
    data=json.loads(out)
    if mode=='record':return data
    s=stats(data)
    frames=[x for x in data["frames"] if x['Submit'] and not x['CountHR'] and x['Last']]
    live=[x for x in frames if x['Stage']==1 and 1100e6<=x['Media']<3800e6]
    s['probe']=[v-u for u,v in zip(live[0]['Probe'],live[-1]['Probe'])]
    s['probeTotal']=frames[-1]['Probe']
    s['attempts']=frames[-1]['Tried']
    s['adopted']=frames[-1]['Adopted']
    s['video']=next((round(x['Submit']/1e6,3) for x in frames if x['PTS']>0),None)
    s['fullWork']=dist([(x['Built']-x['Start'])/1e6 for x in live])
    if s['probeTotal'][1]:raise RuntimeError('glyph verification failed')

    if s['end']!=5 or s['peak']==0 and kind!='off' or s['hz']<59 or s['hz']>61:raise RuntimeError(str(s))
    return s
if __name__=='__main__':
    log,mode,apps,kinds,widths,rates,n,*versions=sys.argv[1:]
    dest=Path(log)
    done={tuple(json.loads(l)[:6]) for l in dest.read_text().splitlines()} if dest.exists() else set()
    for run in range(int(n)):
      for index,kind in enumerate(kinds.split(',')):
       for app in apps:
        for width in map(int,widths.split(',')):
         for rate in map(int,rates.split(',')):
          for build in versions[::1 if (run+index)%2==0 else -1]:
            key=(build,app,kind,width,rate,run)
            if key in done:continue
            result=sample(build,app,kind,width,rate,mode)
            with dest.open('a') as f:print(json.dumps([*key,result],separators=(',',':')),file=f)
            print(key,'OK',flush=True)
