"""Build-only overlays for #40. All changes are local to the test binaries."""
import json,sys,subprocess
from pathlib import Path
here=Path(__file__).resolve().parent
app,source,library,temp=sys.argv[1:]
root=Path(library).resolve()
out=Path(temp).resolve()
subprocess.run([sys.executable,here/'cycle.py',*sys.argv[1:]],check=True)
mapping=json.loads((out/'overlay.json').read_text())
def patch(name,edits,extra=""):
    key=str(root/name)
    s=Path(mapping["Replace"].get(key,key)).read_text(encoding="utf-8")
    for old,new in edits:
        assert s.count(old)==1,(name,old,s.count(old))
        s=s.replace(old,new)
    dest=out/Path(key).name
    dest.write_text(s+extra,encoding="utf-8")
    mapping["Replace"][key]=str(dest)
def timed(signature,metric):
    return signature,signature+'\ndefer func(t time.Time){'+metric+'+=time.Since(t).Nanoseconds()}(time.Now())'
stages=[timed(line,'Stage['+str(i)+']') for i,line in enumerate([
  'func (d *Overlay) advance(r ui.Rect, comments []Cue, ms int64, start *StartMetrics) {',
  'func (d *Overlay) measureWithStart(c Cue, start *StartMetrics) (Metrics, ui.LabelLayout) {',
  'func (d *Overlay) paintLabels(p *ui.Painter, r ui.Rect) {'])]
if '"time"' not in (root/'danmaku/overlay.go').read_text(encoding='utf-8'):stages.append(('import (','import (\n"time"'))
patch('danmaku/overlay.go',stages,'\nvar Stage [4]int64\n')
if (root/'danmaku/burst_windows.go').exists():
    body=(root/'danmaku/burst_windows.go').read_text(encoding='utf-8')
    signature=next(s for s in body.splitlines() if ' primeBatch(' in s)
    patch('danmaku/burst_windows.go',[('package danmaku','package danmaku\nimport "time"'),timed(signature,'Stage[1]')])
imports=[] if '"time"' in (root/'danmaku/placement.go').read_text() else [('import "slices"','import ("slices";"time")')]
patch('danmaku/placement.go',imports+[timed('func (p *placement) place(cues []Cue, i, end int, m Metrics, width, height float32) Box {','Stage[3]')])
patch('mygo/internal/scene/atlas.go',[('import (','import (\n"time"'),('old, stride := a.Pix, a.W*a.BPP','AtlasTrace[0]++;defer func(t time.Time){AtlasTrace[1]+=time.Since(t).Nanoseconds()}(time.Now());old, stride := a.Pix, a.W*a.BPP'),('func (a *Atlas) Put(x, y, w, h int, src []byte, stride int) {','func (a *Atlas) Put(x, y, w, h int, src []byte, stride int) { AtlasTrace[2]++;AtlasTrace[3]+=int64(w*h*a.BPP)')],'\nvar AtlasTrace [4]int64\n')
patch('mygo/internal/text/raster.go',[('import (','import (\n"time"')]+[timed(signature,'RasterTrace') for signature in ['func (s *System) rasterize(key glyphKey, scale, dx float32) GlyphImage {','func (s *System) rasterizeStroke(key glyphKey, scale, dx, width float32) GlyphImage {']],'\nvar RasterTrace int64\n')
patch('mygo/internal/gpu/d3d11/d3d11.go',[timed('func (r *Renderer) syncAtlas(t *texture, a, previous *scene.Atlas, format uint32) error {','UploadTrace')],'\nvar UploadTrace int64\n')
patch('mygo/ui/motion_windows.go',[('import (','import (\n"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"\n"github.com/sh4869221b/niconico-mygo-shared/mygo/internal/text"')],"""
func StageAtlas(reset bool)[6]int64{
 if reset{scene.AtlasTrace=[4]int64{};text.RasterTrace=0;d3d11.UploadTrace=0}
 a:=scene.AtlasTrace;return [6]int64{a[0],a[1],a[2],a[3],text.RasterTrace,d3d11.UploadTrace}
}
""")
line='MotionAttempts++; hr := call(e.engine, engineTransferVideoFrame, f.tex, 0, uintptr(unsafe.Pointer(&rect)), uintptr(unsafe.Pointer(&border)))'
patch('mygo/ui/video/mf_windows.go',[(line,'transferBegan:=time.Now();'+line+';TransferTime+=time.Since(transferBegan).Nanoseconds()')],'\nvar TransferTime int64\n')
# IMFMediaEngineEx::GetStatistics follows SetSourceFromByteStream. Keep
# unavailable/invalid counters distinct from a measured zero.
patch('mygo/ui/video/mf_windows.go',[('MotionRate=callGetDouble(e.engine,23)','MotionRate=callGetDouble(e.engine,23); ReportFrames=e.sampleFrames()')],"""
var ReportFrames [2]int64
func(e *mfEngine) sampleFrames() [2]int64{
 out:=[2]int64{-1,-1}
 if e.ex==0{return out}
 for k:=range out{
   var value [3]uint64
   if failed(call(e.ex,46,uintptr(k),uintptr(unsafe.Pointer(&value)))) {continue}
   switch uint16(value[0]){
   case 3,19:out[k]=int64(uint32(value[1]))
   case 20,21:out[k]=int64(value[1])
   }
 }
 return out
}
""")
(out/'overlay.json').write_text(json.dumps(mapping))
p=out/'player_test.go'
s=p.read_text(encoding='utf-8')+'\n'+(here/'forty.go.in').read_text(encoding='utf-8')
s=s.replace('import (','import (\n"math";"runtime";"runtime/pprof"; dm "github.com/sh4869221b/niconico-mygo-shared/danmaku"')
s=s.replace('messages:=rows(os.Args[3]);', '''width,_:=strconv.Atoi(os.Args[5])
if file:=os.Getenv("CPU_PROFILE");file!=""{
 out,err:=os.Create(file);if err!=nil{panic(err)};defer out.Close()
 if err:=pprof.StartCPUProfile(out);err!=nil{panic(err)};defer pprof.StopCPUProfile()
}
if mode=="record"{record(width,os.Args[3]);return}
if mode=="profile"{for i:=0;i<10;i++{record(width,os.Args[3])};return}
var mem0,mem1 runtime.MemStats
runtime.ReadMemStats(&mem0)
messages:=workload(os.Args[3]);''')
s=s.replace('stream.SetVolume(0)',('pp.visible' if app=='n' else 'n.showComments')+'=os.Args[3]!="off"; stream.SetVolume(0)')
s=s.replace('Width: 960, Height: 540,','Width:width,Height:width*9/16,UseContentSize:true,FullScreen:width==1920,')
s=s.replace('type point struct {','type point struct {\n MF [2]int64; Work [4]int64; Atlas [6]int64;Transfer int64; WindowW,WindowH float32')
s=s.replace('last.ReturnQPC =','last.MF=video.ReportFrames;last.Work=dm.Stage;last.Atlas=ui.StageAtlas(false);last.Transfer=video.TransferTime;last.ReturnQPC =')
s=s.replace('Width: overlay.Width, Media:', 'WindowW:r.W,WindowH:r.H,Width: overlay.Width, Media:')
s=s.replace('if mode=="seek" {','''if mode=="series"{
  switch stage{
  case 1:if p>=3800*time.Millisecond {toggle();advance();c.After(50*time.Millisecond)}
  case 2:if time.Since(changed)>250*time.Millisecond {seek(5600*time.Millisecond);advance()};c.After(50*time.Millisecond)
  case 3:if time.Since(changed)>280*time.Millisecond && p>=5200*time.Millisecond {seek(1450*time.Millisecond);advance()};c.After(50*time.Millisecond)
  case 4:if time.Since(changed)>280*time.Millisecond && p<3000*time.Millisecond {toggle();advance()};c.After(50*time.Millisecond)
  case 5:if p>=2950*time.Millisecond{stop()}
  }
}else if mode=="seek" {''')
s=s.replace('if err := json.NewEncoder(os.Stdout).Encode(map[string]any{','runtime.ReadMemStats(&mem1); if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"alloc":[]uint64{mem1.TotalAlloc-mem0.TotalAlloc,mem1.Mallocs-mem0.Mallocs,uint64(mem1.NumGC-mem0.NumGC),mem1.PauseTotalNs-mem0.PauseTotalNs},')
s=s.replace('int64(mem.Working)','int64(mem.Peak)')
p.write_text(s,encoding='utf-8')
