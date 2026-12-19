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

# Run the unmodified cache path and three isolated variants on one recorder.
s=(here/'moving.go.in').read_text()
s=s.replace('case "same":','''case "lyrics":
 body=fmt.Sprintf("映像 %04d 日の出を見上げて　続く旅路",i)
case "multi":
 body=fmt.Sprintf("字幕 %04d\\n東京　☀️",i)
case "vary":
 body=fmt.Sprintf("歌詞 %04d　test 出発🎵",i)
 if i%13==0{cmd=[]string{"ue","big","blue"}}
 if i%13==1{cmd=[]string{"shita","small"}}
 if i%5==2{body=fmt.Sprintf("おおお %d",i)}
case "same":''')
files={str(root/'danmaku/moving_test.go'):put('moving_test.go',s)}
s=(here/'trial.go.in').read_text().replace('ui.MotionPolicy = mode','ui.MotionFont(mode)')
files[str(root/'danmaku/trial_test.go')]=put('trial_test.go',timed(s,"before"))
files[str(root/'mygo/ui/profile.go')]=put('profile.go','''package ui
import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/text"
var MotionChecks,MotionReplay int
func MotionFont(mode int){text.ProfileFont=mode}
''')
raster=root/'mygo/internal/text/raster.go'
r=raster.read_text()
key0=r.index('func (s *System) place(')
key1=r.index('pk := placeKey',key0)
key2=r.index('frac := float64(x)',key1)
key3=r.index('// Baseline',key2)
r+='''
func (s *System) probePlacement(f *Font, scale float32, subpixel bool) placement{
'''+r[key1:key2]+'''
return pl
}
func (pl placement) probeAt(x float32)(q, n int, carry float32){
'''+r[key2:key3]
start=r.index('func (s *System) lookupLabel(')
finish=r.index('// placement is',start)
body=r[start:finish]
# Split the rare lookup and hint update from the direct-mapped hit.
part=body.index('edge := s.glyphs[key]')
r+=body[:part].replace('lookupLabel','probeLookup')+'''return s.probeMiss(key,hint)
}
func (s *System)probeMiss(key glyphKey,hint *glyphHint)(*atlasEntry,*atlasEntry){
'''+body[part:]
files[str(raster)]=put('raster.go',r)
label=root/'mygo/internal/text/label.go'
s=label.read_text()
a=s.index('func (s *System) CachedLabel')
b=s.index('// CenterLabel',a)
src=s[a:b]
c=src.index('{')+1
t=src[:c]+'\n switch ProfileFont {\n'
orig=src[c:]
more='var ProfileFont int\n'
for version in [0,1,2,3,4]:
 name='probeLabel'+str(version)
 body=orig
 if version in (1,2,4):
  locals='key:=glyphKey{scale:uint32(scale*256 + 0.5),subpixel:subpixel,stroke:stroke}\n'
  change='if key.font!=g.Font {\nkey.font=g.Font\nkey.shade=g.Font.shadeFor(shade)\n'
  if version!=1:
   locals+='var pl placement\n'
   change+='pl=s.probePlacement(g.Font,scale,subpixel)\n}\nq, _, carry := pl.probeAt(pen)\n'
  else:
   change+='}\nq, _, carry := s.place(g.Font, scale, subpixel, pen)\n'
  change+='key.id=g.ID\nkey.subX=uint8(q)\n'
  x=body.index('q, _, carry := s.place')
  y=body.index('edge, e := s.lookupLabel',x)
  body=(body[:x]+change+body[y:]).replace('for i := range glyphs {',locals+'for i := range glyphs {')
 if version in (3,4):body=body.replace('s.lookupLabel(key)','s.probeLookup(key)')
 t+='case '+str(version)+':return s.'+name+'(dst,line,box,clip,scale,width,shade,opaque)\n'
 more+=src[:c].replace('CachedLabel',name)+body
t+='}\npanic("profile variant")\n}\n'+more
files[str(label)]=put('label.go',s[:a]+t+s[b:])
put('motion.json',json.dumps({"Replace":files}))
