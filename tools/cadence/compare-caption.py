"""Compare both implementations for the identical release scene within a disposable test."""
from pathlib import Path
import subprocess,sys,json
h=Path(__file__).resolve().parent
app=sys.argv[1]
local,src,work=[Path(s).resolve() for s in sys.argv[2:]]
subprocess.run([sys.executable,h/'player.py',app,local,src,work],check=True)
subprocess.run([sys.executable,h/'repeat-player.py',src,work],check=True)
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=src,text=True).strip()=='5627af86202b7fd9c3cf64cb2917bcd1b4df0873'
scene=src/'mygo/internal/scene'
before={}
for file in ('damage.go','damage_test.go','transform.go'):
 f=scene/file
 before[file]=f.read_text(encoding='utf-8')
 f.write_bytes(before[file].encode('utf-8'))
raw=(h/'stable-preview.patch').read_bytes().replace(b'\r\n',b'\n')
subprocess.run(['git','-c','core.autocrlf=false','apply','--no-index','--unidiff-zero','--whitespace=error','-'],cwd=src,input=raw,check=True)
for n,v in {'damage.go':'ca922b52ecb65c5de91424adb401181aa5cd508b','transform.go':'78d57ec2929c4c999d5c1bc34bed257a6a3c65b3','damage_test.go':'6d8d7d9514f8796512d9ba83f24ce53d23e40ffb'}.items():
 assert subprocess.check_output(['git','hash-object','--no-filters',str(scene/n)],cwd=src,text=True).strip()==v
print("PROBE sources",app,"matched",flush=True)
def original(file,signature):
 s=before[file];s=s[s.index(signature):]
 return s[:s.index('\n}')+2]
d='func (d *Differ) Diff(s *Scene) ([]image.Rectangle, bool) {'
body=(scene/'damage.go').read_text(encoding='utf-8')
body=body.replace(d,d+'\n if ReferenceBounds{return d.oldDiff(s)}').replace('"image"','"image"\n "slices"')
for old,new in [('Diff','oldDiff'),('same','oldSame'),('sameGlyphs','oldSameGlyphs')]:
 fn=original('damage.go','func (d *Differ) '+old+'(')
 fn=fn.replace('func (d *Differ) '+old+'(','func (d *Differ) '+new+'(').replace('d.same(','d.oldSame(').replace('d.sameGlyphs(','d.oldSameGlyphs(')
 body+='\n'+fn+'\n'
body+="""
var ReferenceBounds bool
func(d *Differ)CheckPartial(q *Differ)bool{
 return slices.Equal(d.damage,q.damage)&&slices.Equal(d.next,q.next)&&slices.Equal(d.encloses2,q.encloses2)
}
"""
(work/'damage.go').write_text(body,encoding='utf-8')
probe=work/'entry_test.go'
s=probe.read_text(encoding='utf-8')
s=s[:s.index('var prev, peak')]
s=s.replace('"encoding/json"','"runtime"').replace('"math"','')
s=s.replace('{"L","H","V","G","E","Q","D"}','{"F","A","B","C","D","E"}')
s=s.replace('stream, err := ui.NewVideoPlayer','runtime.LockOSThread();defer runtime.UnlockOSThread(); stream, err := ui.NewVideoPlayer')
s=s.replace('messages := rows(kind)', '''messages := make([]timedComment,0,660)
  fixed, trailing:=640,1
  switch kind {
    case "F": trailing=0
    case "E": fixed=40
    case "A": fixed=160
    case "C": trailing=16
    case "D": messages=append(messages,timedComment{Body:"先行",VposMs:2400})
  }
  for j:=range fixed {
    body:=fmt.Sprintf("弾幕 %04d",j%5)
    messages=append(messages,timedComment{Body:body,VposMs:2100,Commands:[]string{[]string{"ue","shita"}[j%2]}})
  }
  for j:=range trailing {
    messages=append(messages,timedComment{Body:fmt.Sprintf("後続%02d",j),VposMs:3200+int64(j)})
  }
  sort.SliceStable(messages,func(i,j int)bool{return messages[i].VposMs<messages[j].VposMs})
 ''')
assert '後続' in s and 'case "C": trailing' in s
s+="""
 var trial ui.TransformTrial
 for _,ms:=range []int64{0,1000,1500,2000,2100,2200,2300}{rec.Frame(time.Duration(ms)*time.Millisecond/time.Duration(rate))}
 for i:=144/rate;i<=264/rate;i++{
    f:=rec.Frame(time.Duration(i)*time.Second/60)
    if overlay.Last!=int64(i*rate*1000/60){t.Fatal("clock",overlay.Last)}
    trial.Sample(f,func()int64{return clicks(timerProc)},timerRate)
 }
 trial.Finish(width,kind,rate)
}
"""
probe.write_text(s,encoding='utf-8')
cfg={'Replace':{str(local/'shared_entry_test.go'):str(probe),str(src/'mygo/ui/shape_motion.go'):str(h/'shape-pair.go.in')}}
for name in ('damage.go',):cfg['Replace'][str(scene/name)]=str(work/name)
(work/'paired.json').write_text(json.dumps(cfg))
