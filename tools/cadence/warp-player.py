"""Test explicit WARP in one executable per pinned player, switching only the text batch cutoff."""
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
change(d/"shared.go", "var newDevice = device.Acquire\n", "var newDevice = device.AcquireWARP\n")
change(gpu/"gpu.go","type Builder struct {","type Builder struct {\n KeepTextRuns bool")
change(gpu/"gpu.go","fits := area <= joinArea","""fits := area <= joinArea
 if b.KeepTextRuns && bt.Count>=8 && (bt.Class==ClassGlyph || bt.Class==ClassSubpixel){
    fits=false
 }""")
change(d/"d3d11.go","r.b.Classes = true",'''r.b.Classes = true
 r.b.KeepTextRuns = r.warp && os.Getenv("MEASURE_RUNS")=="keep"''')
change(d/"d3d11.go","DrawEnd=time.Now()","DrawEnd=time.Now(); MotionBatches=len(r.b.Batches)")
change(d/"d3d11.go","var MotionWarp bool","var MotionWarp bool\nvar MotionBatches int")
change(root/"mygo/ui/motion_windows.go","func SoftwareRenderer()","func MotionBatches()int{return d3d11.MotionBatches}\nfunc SoftwareRenderer()")
change(work/"player_test.go","Stage int; GlyphCapacity int;", "Stage int; GlyphCapacity,Batches int;")
change(work/"player_test.go","last.Software=ui.SoftwareRenderer();", "last.Batches=ui.MotionBatches();last.Software=ui.SoftwareRenderer();")
overlay.write_text(json.dumps({"Replace":replacements}),encoding="utf-8")
