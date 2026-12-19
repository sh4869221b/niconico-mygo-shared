"""Check the subpixel atlas route with the original software renderer and both recorded player views."""
from pathlib import Path
import subprocess,sys,json
h=Path(__file__).resolve().parent
app=sys.argv[1]
local,src,work=[Path(s).resolve() for s in sys.argv[2:]]
subprocess.run([sys.executable,h/'player.py',app,local,src,work],check=True)
subprocess.run([sys.executable,h/'repeat-player.py',src,work],check=True)
d=src/'mygo/internal/scene/damage.go'
t=src/'mygo/internal/raster/damage_test.go'
original=d.read_text(encoding='utf-8')
assert original.count('if g.Colored {')==1
for stage in [0,1]:
    repl={str(t):str(h/'damage_test.go.in')}
    if stage:
        (work/'fixed.go').write_text(original.replace('if g.Colored {','if g.Colored || g.Subpixel {'),encoding='utf-8')
        repl[str(d)]=str(work/'fixed.go')
    config=work/'damage-test.json'
    config.write_text(json.dumps(dict(Replace=repl)))
    args=['go','test','-count=1','-v','-overlay',config,'-mod=readonly','-buildvcs=false','-run','^TestGlyphDamageUsesSampledAtlas$','./mygo/internal/raster']
    p=subprocess.run(args,cwd=src,text=True,encoding='utf-8',errors='replace',stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    print(p.stdout,flush=True)
    if not stage:
        assert p.returncode==1 and 'incremental rendering missed changed glyph pixels' in p.stdout and 'redrew for an unrelated atlas' in p.stdout
    else:
        assert p.returncode==0 and p.stdout.count('--- PASS:')==4
    print('PROBE glyph-damage',stage,p.returncode,flush=True)
# One test goroutine, no concurrent view drawing.
(work/'damage.go').write_text(original.replace('if g.Colored {','if g.Subpixel { ProbeCompared++ }; if g.Colored || (ProbeNew && g.Subpixel) {')+'''
var ProbeNew bool
var ProbeCompared int
''',encoding='utf-8')
(work/'record.go').write_text("""package ui
import (
 "image"
 "slices"
 "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)
type DamagePair struct{
 before,after scene.Differ
 Stats [12]int
}
func(d *DamagePair) AddFrame(f *scene.Scene){
 d.Stats[0]++
 d.Stats[1]+=len(f.Glyphs)
 for i:=range f.Glyphs{if f.Glyphs[i].Subpixel{d.Stats[2]++}}
 scene.ProbeNew=false;scene.ProbeCompared=0
 a,x:=d.before.Diff(f)
 d.Stats[3]+=scene.ProbeCompared
 d.before.Remember(f)
 scene.ProbeNew=true;scene.ProbeCompared=0
 b,y:=d.after.Diff(f)
 d.Stats[4]+=scene.ProbeCompared
 d.after.Remember(f)
 if x!=y{panic("generation mismatch")}
 if !x{d.Stats[5]++;return}
 if !slices.Equal(a,b){d.Stats[6]++}
 if len(a)==0 && len(b)>0{d.Stats[7]++}
 if len(b)==0 && len(a)>0{d.Stats[8]++}
 area:=func(set []image.Rectangle)int{n:=0;for _,r:=range set{n+=r.Dx()*r.Dy()};return n}
 d.Stats[9]+=area(a)
 d.Stats[10]+=area(b)
 if len(a)>0{d.Stats[11]++}
}
""",encoding='utf-8')
probe=work/'entry_test.go'
s=probe.read_text(encoding='utf-8')
s=s[:s.index('var prev, peak')]
s=s.replace('"encoding/json"','"runtime"').replace('"math"','')
s=s.replace('{"L","H","V","G","E","Q","D"}','{"L","H","Q","R","T","W"}')
s=s.replace('stream, err := ui.NewVideoPlayer','runtime.LockOSThread();defer runtime.UnlockOSThread(); stream, err := ui.NewVideoPlayer')
s+="""
 var probe ui.DamagePair
 for i:=0;i<=300/rate;i++{
    f:=rec.Frame(time.Duration(i)*time.Second/60)
    if overlay.Last!=int64(i*rate*1000/60){t.Fatal("clock",overlay.Last)}
    probe.AddFrame(f)
 }
 fmt.Println("STEP damage",width,kind,rate,probe.Stats)
}
"""
probe.write_text(s,encoding='utf-8')
cfg={'Replace':{str(local/'shared_entry_test.go'):str(probe),str(d):str(work/'damage.go'),str(src/'mygo/ui/damage_trace.go'):str(work/'record.go')}}
(work/'paired.json').write_text(json.dumps(cfg))
