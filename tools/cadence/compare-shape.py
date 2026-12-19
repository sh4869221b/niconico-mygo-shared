"""Compare both implementations for the identical release scene within a disposable test."""
from pathlib import Path
import subprocess,sys,json
h=Path(__file__).resolve().parent
app=sys.argv[1]
local,src,work=[Path(s).resolve() for s in sys.argv[2:]]
subprocess.run([sys.executable,h/'player.py',app,local,src,work],check=True)
subprocess.run([sys.executable,h/'repeat-player.py',src,work],check=True)
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=src,text=True).strip()=='a37dc7f816922b75a9bd8e600d879bfa19dc5f92'
scene=src/'mygo/internal/scene'
before={}
for file in ('damage.go','transform.go'):
 f=scene/file
 before[file]=f.read_text(encoding='utf-8')
 f.write_bytes(before[file].encode('utf-8'))
raw=(h/'shape-preview.patch').read_bytes().replace(b'\r\n',b'\n')
subprocess.run(['git','-c','core.autocrlf=false','apply','--no-index','--unidiff-zero','--whitespace=error','-'],cwd=src,input=raw,check=True)
for n,v in {'damage.go':'c65c435bab64525b4504f4ebf89ea217f8f2dd7d','transform.go':'78d57ec2929c4c999d5c1bc34bed257a6a3c65b3','damage_test.go':'994f846a97723e7433f094ebff8c4a789a9c5fc6'}.items():
 assert subprocess.check_output(['git','hash-object','--no-filters',str(scene/n)],cwd=src,text=True).strip()==v
print("PROBE sources",app,"matched",flush=True)
def original(file,signature):
 s=before[file];s=s[s.index(signature):]
 return s[:s.index('\n}')+2]
g='func Reshaped(s *Scene, op *Op) bool {'
d='func (d *Differ) opBounds(s *Scene, out []image.Rectangle) []image.Rectangle {'
body=(scene/'damage.go').read_text(encoding='utf-8')
body=body.replace(d,d+'\n if ReferenceBounds{return d.oldBounds(s,out)}').replace('"image"','"image"\n "slices"') if '"slices"'not in body else body.replace(d,d+'\n if ReferenceBounds{return d.oldBounds(s,out)}')
body+='\n'+original('damage.go',d).replace('opBounds','oldBounds').replace('Reshaped(s, op)','priorShape(s, op)')+'\n'
body+="""
var ReferenceBounds bool
func(d *Differ)CheckPartial(q *Differ)bool{
 return slices.Equal(d.damage,q.damage)&&slices.Equal(d.next,q.next)&&slices.Equal(d.encloses2,q.encloses2)
}
"""
(work/'damage.go').write_text(body,encoding='utf-8')
body=(scene/'transform.go').read_text(encoding='utf-8')
body=body.replace(g,g+'\n if ReferenceBounds{return priorShape(s,op)}')
body+='\n'+original('transform.go',g).replace('Reshaped(','priorShape(')+'\n'
(work/'transform.go').write_text(body,encoding='utf-8')
probe=work/'entry_test.go'
s=probe.read_text(encoding='utf-8')
s=s[:s.index('var prev, peak')]
s=s.replace('"encoding/json"','"runtime"').replace('"math"','')
s=s.replace('{"L","H","V","G","E","Q","D"}','{"L","H","Q","R","T","W"}')
s=s.replace('stream, err := ui.NewVideoPlayer','runtime.LockOSThread();defer runtime.UnlockOSThread(); stream, err := ui.NewVideoPlayer')
s+="""
 var trial ui.TransformTrial
 for i:=0;i<=300/rate;i++{
    f:=rec.Frame(time.Duration(i)*time.Second/60)
    if overlay.Last!=int64(i*rate*1000/60){t.Fatal("clock",overlay.Last)}
    trial.Sample(f,func()int64{return clicks(timerProc)},timerRate)
 }
 trial.Finish(width,kind,rate)
}
"""
probe.write_text(s,encoding='utf-8')
cfg={'Replace':{str(local/'shared_entry_test.go'):str(probe),str(src/'mygo/ui/shape_motion.go'):str(h/'shape-pair.go.in')}}
for name in before:cfg['Replace'][str(scene/name)]=str(work/name)
(work/'paired.json').write_text(json.dumps(cfg))
