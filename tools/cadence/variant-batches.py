"""Compare the existing D3D11 class pipelines at fixed draw order and coverage."""
from pathlib import Path
import sys
base=Path(sys.argv[1]).resolve()
lab=Path(__file__).resolve().parent
dest=base/'mygo/measureframes'
dest.mkdir(exist_ok=True)
d=base/'mygo/internal/gpu/d3d11'
(d/'probe_batch_windows.go').write_text('''package d3d11
func(o *Offscreen) ProbeRead()([]byte,error){p,_,e:=o.r.read();return p,e}
func(o *Offscreen) ProbeMode(separate bool){o.r.b.NoJoin=separate}
func(o *Offscreen) ProbeDraws()(int,int,int){
 b:=&o.r.b
 mixed:=0
 for _,bt:=range b.Batches {
   if c:=bt.Classes();c==48||c==80||c==96||c==112 { mixed+=int(bt.Count) }
 }
 return len(b.Batches),mixed,len(b.Instances)
}
''',encoding='utf-8')
code=(lab/'frames.go.in').read_text(encoding='utf-8')
fixture=(lab/'main_windows.go').read_text(encoding='utf-8')
rows=fixture[fixture.index('type row struct'):fixture.index('type point struct')]
code=code.replace('// rows',rows)
code=code.replace('"runtime"','"runtime"\n "strings"\n "slices"')
code=code.replace('Glyphs, Class48, Class112, Total, Different, Max int','Glyphs,Different,Max int\n Draws,Mixed,Total [2]int')
code=code.replace('"L", "M", "T", "H", "R"','"L", "M", "H", "W", "J", "R"')
code=code.replace('w == 1920 && mode == "R"','w == 1920 && (mode=="R"||mode=="J")')
code=code.replace('d3d11.Specialize = m == 1','gpu.ProbeMode(m==1)')
code=code.replace('gpu.ProbeImage()', 'gpu.ProbeRead()').replace('known = pixels','known = slices.Clone(pixels)')
code=code.replace('stats.Class48, stats.Class112, stats.Total = gpu.ProbeCounts()','stats.Draws[m],stats.Mixed[m],stats.Total[m]=gpu.ProbeDraws()')
code=code.replace('frame < 9','frame < 8')
assert "stats.Draws[m]" in code and "ProbeMode" in code
(dest/'main.go').write_text(code,encoding='utf-8')
