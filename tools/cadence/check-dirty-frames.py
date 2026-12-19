"""Compare per-pixel software rendering of the same recorded release player frames."""
from pathlib import Path
import subprocess,json,sys
h=Path(__file__).resolve().parent
app=sys.argv[1]
local,src,work=[Path(s).resolve() for s in sys.argv[2:]]
subprocess.run([sys.executable,h/'compare-damage.py',app,local,src,work],check=True)
ov=work/'paired.json'
d=json.loads(ov.read_text())['Replace']
overlay={str(src/'mygo/internal/scene/damage.go'):str(work/'damage.go'),str(src/'mygo/internal/gpu/d3d11/subpixel_windows_test.go'):str(h/'subpixel_windows_test.go.in')}
(work/'retained.json').write_text(json.dumps(dict(Replace=overlay)))
f=work/'record.go'
f.write_text("""package ui
import(
 "bytes"
 "fmt"
 "slices"
 "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/raster"
 "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/scene"
)
type DamagePair struct{
 before,after,reference raster.Renderer
 Stats [8]int
}
func(d *DamagePair) Close(){
 d.before.Release()
 d.after.Release()
 d.reference.Release()
}
func(d *DamagePair) AddFrame(f *scene.Scene){
 d.Stats[0]++
 d.Stats[1]+=len(f.Glyphs)
 for i:=range f.Glyphs{if f.Glyphs[i].Subpixel{d.Stats[2]++}}
 scene.ProbeNew=false
 a:=d.before.Render(f)
 scene.ProbeNew=true
 b:=d.after.Render(f)
 equal:=bytes.Equal(d.before.Image.Pix,d.after.Image.Pix)
 if !equal{d.Stats[3]++}
 if !slices.Equal(a,b){d.Stats[4]++}
 if !equal || !slices.Equal(a,b) || d.Stats[0]%60==0 {
   d.Stats[5]++
   d.reference.Invalidate()
   d.reference.Render(f)
   before:=bytes.Equal(d.before.Image.Pix,d.reference.Image.Pix)
   after:=bytes.Equal(d.after.Image.Pix,d.reference.Image.Pix)
   if !before || !after {fmt.Println("PROBE redraw",d.Stats[0],before,after,equal)}
   if !before {d.Stats[6]++}
   if !after {d.Stats[7]++}
 }
}
""",encoding='utf-8')
f=work/'entry_test.go'
s=f.read_text(encoding='utf-8').replace('testMixedReleaseEntry(t, width, kind, rate)','if width==1920 && (rate==2 && (kind=="L" || kind=="T" || kind=="H")) {testMixedReleaseEntry(t, width, kind, rate)}')
s=s.replace('var probe ui.DamagePair','var probe ui.DamagePair;defer probe.Close()').replace('STEP damage','STEP pixels')
f.write_text(s,encoding='utf-8')
