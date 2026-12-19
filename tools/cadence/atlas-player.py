"""Instrument the app copies via Go overlays. No change to timing or display policy."""
import sys, json
from pathlib import Path
src, work = (Path(x).resolve() for x in sys.argv[1:3])
lab = Path(__file__).resolve().parent
ui=src/"mygo/ui"
text=src/"mygo/internal/text"
scene=src/"mygo/internal/scene"
module="github.com/sh4869221b/niconico-mygo-shared/mygo/internal/text"

def put(file, value):
    file.write_text(value,encoding='utf-8')

def patch(file, old, new):
    value=file.read_text(encoding="utf-8")
    assert value.count(old)==1,(file,old)
    put(file,value.replace(old,new))

# Time growth and relocation as a unit in both the recorder and clip runs.
raster=text/"raster.go"
s=raster.read_text(encoding="utf-8")
stmt="a.GrowFor(need*2, size, grow)\n\tpos, ok := a.Repack(rects)"
if stmt not in s:stmt="pos, ok := a.RepackFor(rects, need*2, size, grow)"
assert s.count(stmt)==1
s=s.replace('"image"','"image"\n "sync"\n "time"')
s=s.replace(stmt,'''oldW,oldH:=a.W,a.H
    pixels:=0
    for _,r:=range rects{pixels+=r.Dx()*r.Dy()}
    then:=time.Now()
    '''+stmt+'''
    cost:=time.Since(then)
    did:=0
    if ok{did=1}
    traceLock.Lock()
    trace=append(trace,[9]int64{int64(oldW),int64(oldH),int64(a.W),int64(a.H),int64(a.BPP),int64(len(rects)),int64(pixels),int64(did),cost.Nanoseconds()})
    traceLock.Unlock()''')
s+='''
var traceLock sync.Mutex
var trace [][9]int64
func CollectedRepackTrace()[][9]int64{traceLock.Lock();defer traceLock.Unlock();ret:=trace;trace=nil;return ret}
'''
put(work/"raster.go",s)
put(work/"repack.go",'package ui\nimport "'+module+'"\nfunc RepackTraces()[][9]int64{return text.CollectedRepackTrace()}\n')

for basename in ["entry-overlay.json","overlay.json"]:
    file=work/basename
    data=json.loads(file.read_text())
    data["Replace"].update({str(raster):str(work/"raster.go"),str(ui/"repack.go"):str(work/"repack.go")})
    put(file,json.dumps(data))
patch(work/"player_test.go","Stage int;", "Stage int; Repack [][9]int64;")
patch(work/"player_test.go","last.GlyphCapacity = ui.GlyphCapacity","last.GlyphCapacity = ui.GlyphCapacity; last.Repack=ui.RepackTraces()")
patch(work/"entry_test.go",'"L", "H", "T", "S"','"L", "M", "H", "U"')
patch(work/"entry_test.go",'var prev, peak, total, used int','''ui.RepackTraces()
    var repacks [][11]int64
    var prev, peak, total, used int''')
patch(work/"entry_test.go",'f := rec.Frame(time.Duration(i) * time.Second / 60)','''startTime:=time.Now()
        f := rec.Frame(time.Duration(i) * time.Second / 60)
        totalCost:=time.Since(startTime)
        for _,row:=range ui.RepackTraces(){
            var value [11]int64
            value[0]=int64(i)
            copy(value[1:],row[:])
            value[10]=totalCost.Nanoseconds()
            repacks=append(repacks,value)
        }''')
patch(work/"entry_test.go",'"Samples": samples','"Samples": samples,"Repacks":repacks')
for file in ["entry_test.go","player_test.go"]:
    patch(work/file,'case "M":', 'case "U":step,burst=25,250;case "M":')
    patch(work/file,'list = append(list, row{body, at, commands})','''if mode=="U" && i>=8000/step {
            body=fmt.Sprintf("歌詞 %04d %c%c%c",i,rune(0x4e00+i),rune(0x4f90+i),rune(0x0400+i%128))
        }
        list = append(list, row{body, at, commands})''')
extra={}
for f in ["pair","random"]:
    target=work/(f+"_test.go")
    put(target,(lab/(f+".go.in")).read_text(encoding="utf-8"))
    extra[str(scene/target.name)]=str(target)
put(work/"trial-overlay.json",json.dumps({"Replace":extra}))
