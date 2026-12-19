"""Test atlas ownership and upload costs through ui.NewTestFrames."""
from pathlib import Path
import json,sys
h=Path(__file__).resolve().parent
src,out=[Path(x).resolve() for x in sys.argv[1:3]]
out.mkdir(exist_ok=True,parents=True)
d=src/'mygo/internal/gpu/d3d11/d3d11.go'
s=d.read_text()
def one(old,new):
 global s
 assert s.count(old)==1,old
 s=s.replace(old,new)
one('if err := r.syncAtlas(&r.mask, s.MaskAtlas','''if AtlasMode!=0{
 if r.atlases[0]!=s.MaskAtlas {r.mask.gen=0}
 if r.atlases[1]!=s.ColorAtlas {r.color.gen=0}
}
if err := r.syncAtlas(&r.mask, s.MaskAtlas''')
one('if t.tex == 0 || t.gen != a.Generation() || t.w != a.W || t.h != a.H {','if t.tex == 0 || t.srv==0 || AtlasMode!=2 && t.gen != a.Generation() || t.w != a.W || t.h != a.H { AtlasCreate++;')
one('rects, full := a.Changes(t.gen, t.ver)','rects, full := a.Changes(t.gen, t.ver);if full{AtlasUpdate++};t.gen=a.Generation()')
s+='\nvar AtlasMode,AtlasCreate,AtlasUpdate int\n'
(out/'d3d11.go').write_text(s)
(out/'probe.json').write_text(json.dumps({'Replace':{str(d):str(out/'d3d11.go'),str(src/'mygo/ui/owner_windows_test.go'):str(h/'owner_test.go.in')}}))
