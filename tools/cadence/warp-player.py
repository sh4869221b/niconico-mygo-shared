"""Test explicit WARP in one executable per pinned player, with a 1024-glyph floor and a limited number of splits."""
import json
import sys
from pathlib import Path

root,work=[Path(p).resolve() for p in sys.argv[1:3]]
overlay=work/'overlay.json'
replacements=json.loads(overlay.read_text(encoding="utf-8"))["Replace"]


def change(path, old, new):
    src=Path(replacements.get(str(path),path))
    data=src.read_text(encoding="utf-8")
    assert data.count(old)==1, (path,old)
    dest=work/path.name
    dest.write_text(data.replace(old,new),encoding="utf-8")
    if dest!=path:
        replacements[str(path)]=str(dest)


gpu=root/"mygo/internal/gpu"
d=gpu/"d3d11"
if sys.argv[3]=="warp":change(d/"shared.go", "var newDevice = device.Acquire\n", "var newDevice = device.AcquireWARP\n")
change(gpu/"gpu.go","type Builder struct {","type Builder struct {\n KeepTextRuns bool")
change(gpu/"gpu.go","bt := &b.Batches[n-1]\n\t// The pixels","""bt := &b.Batches[n-1]
 if b.KeepTextRuns && n<1024 && bt.Count>=8 && (bt.Class==ClassGlyph || bt.Class==ClassSubpixel){
   b.joinSmall=false
   return
 }
 // The pixels""")
change(d/"d3d11.go","s = b.Build(s, r.imageView)",'''b.KeepTextRuns=keep && r.warp && b==&r.b && len(s.Glyphs)>=1024
 s = b.Build(s, r.imageView)''')
change(d/"d3d11.go","var MotionWarp bool",'''var MotionWarp bool
var keep = os.Getenv("MEASURE_RUNS")=="keep"''')
change(d/"d3d11.go","DrawEnd=time.Now()","DrawEnd=time.Now(); MotionBatches=len(r.b.Batches)")
change(d/"d3d11.go","var MotionWarp bool","var MotionWarp bool\nvar MotionBatches int")
change(root/"mygo/ui/motion_windows.go","func SoftwareRenderer()","func MotionBatches()int{return d3d11.MotionBatches}\nfunc SoftwareRenderer()")
change(work/"player_test.go","Stage int; GlyphCapacity int;", "Stage int; GlyphCapacity,Batches int;")
change(work/"player_test.go","last.Software=ui.SoftwareRenderer();", "last.Batches=ui.MotionBatches();last.Software=ui.SoftwareRenderer();")
overlay.write_text(json.dumps({"Replace":replacements}),encoding="utf-8")
mf=work/"mf_windows.go"
marker="e.traceMeasure58Frame(tick, pts, changed, decision, stepStamp, step)"
change(mf,"var MotionVideoPTS int64","var MotionVideoPTS int64\nvar SeekProbe [11]int64")
change(mf,marker,marker+"""
 e.mu.Lock()
 SeekProbe=[11]int64{int64(tick),pts,int64(decision),int64(step),int64(e.seekEvents),int64(e.resought),int64(e.state)}
 if !e.seekSince.IsZero(){SeekProbe[7]=1}
 if e.pictured{SeekProbe[8]=1}
 if changed{SeekProbe[9]=1}
 e.mu.Unlock()
 SeekProbe[10]=int64(1000000*callGetDouble(e.engine, engineGetCurrentTime))
""")
change(work/"player_test.go","Stage int; GlyphCapacity,Batches int;", "Stage int; Probe [11]int64; GlyphCapacity,Batches int;")
change(work/"player_test.go","Stage:stage,", "Stage:stage,Probe:video.SeekProbe,")
