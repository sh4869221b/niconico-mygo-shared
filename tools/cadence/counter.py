"""Generate test-only overlays. No source changes to the two packages."""
from pathlib import Path
import json,sys
here=Path(__file__).resolve().parent
root,work=[Path(s).resolve() for s in sys.argv[1:3]]
work.mkdir(parents=True,exist_ok=True)
def put(filename,content):
 path=work/filename
 path.write_text(content,encoding="utf-8")
 return str(path)
def timed(source,ident):
 src=source.replace('import (','import (\n "syscall"\n "unsafe"')
 src+="""
var qpcModule = syscall.NewLazyDLL("kernel32.dll")
var qpcCounter = qpcModule.NewProc("QueryPerformanceCounter")
var qpcRate = readQPC(qpcModule.NewProc("QueryPerformanceFrequency"))
func readQPC(p *syscall.LazyProc) int64 {
 var n int64
 r, _, _ := p.Call(uintptr(unsafe.Pointer(&n)))
 if r==0 || n<=0 {panic("bad QPC reading")}
 return n
}
func qpc() int64 {return readQPC(qpcCounter)}
func elapsedQPC(start int64) time.Duration {
 return time.Duration((qpc()-start)*1000000000/qpcRate)
}
"""
 src=src.replace('time.Now()', 'qpc()').replace('time.Since('+ident+')','elapsedQPC('+ident+')')
 assert src.count('elapsedQPC(')>=2
 return src
s=(here/'pair.go.in').read_text()
files={str(root/'mygo/internal/scene/qpc_test.go'):put('pair_test.go',timed(s,"start"))}
put("timing.json",json.dumps({"Replace":files}))
s=(here/'moving.go.in').read_text()
files={str(root/'danmaku/moving_test.go'):put('moving_test.go',s)}
s=(here/'trial.go.in').read_text()
files[str(root/'danmaku/trial_test.go')]=put('trial_test.go',timed(s,"before"))
ui=root/'mygo/ui/text_label.go'
s=ui.read_text(encoding="utf-8")
s=s.replace('type LabelPainter struct {','''var MotionPolicy, MotionReplay, MotionChecks int
type motionColumn struct { layout *text.Layout; x float32; count uint32; rows uint64 }
type LabelPainter struct {
    columns [8]motionColumn
''')
target='if l.Params.Align == text.Center && len(l.Runes) > 0 && len(p.s.Glyphs) >= 128 {'
assert s.count(target)==1
s=s.replace(target,'''use:=l.Params.Align==text.Center
 if !use && len(l.Runes)>0 && len(p.s.Glyphs)>=128 {
  if MotionPolicy>0 {
    index:=int(math.Float32bits(r.X)*0x9e3779b9>>29 ^ uint32(l.Runes[len(l.Runes)-1]))&7
    c:=&labels.columns[index]
    mask:=uint64(1)<<(math.Float32bits(r.Y)*0x9e3779b9>>26)
    if c.layout!=l || c.x!=r.X {
      *c=motionColumn{l,r.X,1,mask}
    }else{
      c.count++
      repeated:=c.rows&mask!=0
      c.rows|=mask
      if repeated && MotionPolicy==15 { c.rows=^uint64(0) }
      switch MotionPolicy{
      case 4:use=c.count>4
      case 14,15:use=repeated
      case 16:use=repeated || c.count>12
      case 17:use=repeated && c.count>4
      }
    }
  }
 }
 if use && len(l.Runes)>0 && len(p.s.Glyphs)>=128{
 MotionChecks++
''').replace('if labels.replay(repeated, stamp) {','if labels.replay(repeated, stamp) {MotionReplay++')
files[str(ui)]=put('trial_ui.go',s)
put('motion.json',json.dumps({"Replace":files}))
