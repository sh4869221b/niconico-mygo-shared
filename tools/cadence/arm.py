from sample import dist
from pathlib import Path
import subprocess,json,sys
sys.stdout.reconfigure(encoding='utf-8',errors='replace')
player,version=sys.argv[1:3]
def run(fps,method,rate,mode="L"):
    arg=[player,str(Path(__file__).parent/(str(fps)+".mp4")),str(rate),mode,method]
    label=f"{method}-{fps}-{rate}-{mode}"
    try:
        trial=subprocess.run(arg,capture_output=True,timeout=18)
        if trial.stderr:print("warning",label,trial.stderr.decode('utf-8','replace')[-280:])
        frames=json.loads(trial.stdout)
        actual=[f for f in frames if f['Rate']==rate]
        seq=[f for f in actual if f['Media']>1300e6]
        report=dict(n=len(frames),at_rate=len(actual),live=len(seq),maxClock=max((f['Media'] for f in frames),default=0)/1e6)
        if actual:
            report['first']=[(int(x['Media']/1e6), x['NativeRate'],x['DefaultRate'],x['NativePaused'],x['Preparing']) for x in actual[:4]]
            end=actual[-1]
            report['last']={k:end[k]for k in ['NativeRate','DefaultRate','Media','PTS','Buffer','NativePaused','Seeking','NativeReady','Rate','Requested']}
        if len(seq)>2:
            report['effective']=round((seq[-1]['Media']-seq[0]['Media'])/(seq[-1]['Start']-seq[0]['Start']),3)
            report['media']=dist([(b['Media']-a['Media'])/1e6 for a,b in zip(seq,seq[1:])])
            report['build']=dist([(b['Start']-a['Start'])/1e6 for a,b in zip(seq,seq[1:])])
        print("native",label,json.dumps(report,separators=(',',':')),flush=True)
    except Exception as e:print("error",label,e)


for method in ("later","noquery","set","aftercheck","current","three"):run(30,method,2)
for method in ("later","noquery","set","current"):run("30a",method,2)
for rate in (.5,.75,1,1.25,1.5,1.75,2):run(60,"current",rate)
run(60,"current",2,"H")
for i in range(3):run("30a","current",2)
