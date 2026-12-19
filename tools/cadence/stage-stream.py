"""Pin the delayed local HLS fixture while comparing the current Desktop release."""
from pathlib import Path
import subprocess
import sys

out=Path(sys.argv[1]).resolve()
source="47b68185d467fd68840d97ea45116cabd0d7c71a"
def read(file):
    return subprocess.check_output(["git","show",source+":tools/cadence/"+file])
for file in ("sample.py","player.py","watch.py","sensor.go.in","main_windows.go",
             "hls/index.m3u8",*["hls/clip%02d.ts"%i for i in range(12)]):
    (out/file).parent.mkdir(parents=True,exist_ok=True)
    (out/file).write_bytes(read(file))
s=read("stream.py").decode("utf-8")
s=s.replace('str(rate),"M",method','str(rate),"H",method')
s=s.replace('for rate in ((1,2) if not cycle else ((1,) if platform=="X64" else (2,))):','for rate in (1,2):')
s=s.replace('for cycle in range(4):','for cycle in range(3):')
s=s.replace('report=dict(final=final,','''stable=intervals(lambda a,b:a["OverlayMS"]==b["OverlayMS"])
    recorded=[[round(z["Start"]/1e6,3),round(z["Media"]/1e6,3),z["OverlayMS"],round(z["PTS"]/1e6,3),z["Count"],z["Glyphs"],int(z["Buffer"])]for z in rows]
    print("samples",ref+"-"+str(rate)+"-"+str(cycle)+"-"+method,json.dumps(recorded,separators=(',',':')),flush=True)
    report=dict(stable=stable,final=final,''')
assert 'str(rate),"H",method' in s and 'stable=stable' in s
(out/"stream.py").write_text(s,encoding="utf-8")
