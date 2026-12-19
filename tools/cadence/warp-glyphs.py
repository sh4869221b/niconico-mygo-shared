"""Isolated WARP measurements. Compare selective use of existing glyph shaders."""
from pathlib import Path
import sys

base = Path(sys.argv[1]).resolve()
lab = Path(__file__).resolve().parent
dest = base / "mygo/measureframes"
dest.mkdir(exist_ok=True)
gpu = base / "mygo/internal/gpu"
d = gpu / "d3d11"


def edit(file, before, after):
    source = file.read_text(encoding="utf-8")
    assert source.count(before) == 1, before
    file.write_text(source.replace(before, after), encoding="utf-8")


edit(gpu / "gpu.go", "type Builder struct {", "type Builder struct {\n ProbeMode int")
edit(gpu / "gpu.go", "fits := area <= joinArea", """fits := area <= joinArea
 if bt.Class==ClassGlyph || bt.Class==ClassSubpixel {
   switch b.ProbeMode {
   case 1: fits = fits && bt.Count < 6
   case 2: fits = fits && bt.Count < 8
   case 3: fits = fits && area <= 64*64
   }
 }""")
edit(d / "shared.go", "var newDevice = device.Acquire\n", "var newDevice = device.AcquireWARP\n")
(d / "probe_batch_windows.go").write_text("""package d3d11
func(o *Offscreen) ProbeRead()([]byte,error){p,_,e:=o.r.read();return p,e}
func(o *Offscreen) ProbeMode(mode int){o.r.b.ProbeMode=mode}
func(o *Offscreen) ProbeDevice()(string,bool){f:=Frames{r:o.r};return f.Name(),o.r.Software()}
func(o *Offscreen) ProbeDraws()(int,int,int){
 b:=&o.r.b
 mixed:=0
 for _,bt:=range b.Batches {
   if c:=bt.Classes();c==48||c==80||c==96||c==112 { mixed+=int(bt.Count) }
 }
 return len(b.Batches),mixed,len(b.Instances)
}
""", encoding="utf-8")

code = (lab / "frames.go.in").read_text(encoding="utf-8")
fixture = (lab / "main_windows.go").read_text(encoding="utf-8")
rows = fixture[fixture.index("type row struct"):fixture.index("type point struct")]
rows = rows.replace('case "W":', 'case "S":step,burst=200,1500; case "W":')
rows = rows.replace('if mode == "W" &&', '''if mode=="S" && i>=8000/step{
  commands=nil
  body=fmt.Sprintf("左%d",i%5)+strings.Repeat("　",78)+"右"
 }
 if mode == "W" &&''')
code = code.replace("// rows", rows).replace('"runtime"', '"runtime"\n "strings"\n "slices"')
code = code.replace("Glyphs, Class48, Class112, Total, Different, Max int",
                    "Glyphs int\n Draws,Mixed,Total,Different,Max [4]int").replace("[2][]int64", "[4][]int64")
code = code[:code.index("device, e :=")] + code[code.index("gpu, e :="):]
code = code.replace("defer gpu.Release()", """defer gpu.Release()
 adapter,software:=gpu.ProbeDevice()
 fmt.Println("adapter",adapter,software)
 if !software{panic("expected explicit WARP") }""")
code = code.replace('"L", "M", "T", "H", "R"', '"L", "M", "H", "S", "W", "J", "R"')
code = code.replace('w == 1920 && mode == "R"', 'w == 1920 && (mode=="J"|| mode=="R")')
code = code.replace("frame < 9", "frame < 8")
code = code.replace("d3d11.Specialize = m == 1", "gpu.ProbeMode(m)")
code = code.replace("for j, m := range []int{0, 1, 0, 1, 1, 0} {\n\t\t\t\tm ^= frame & 1",
                    """for j:=range 12{
 m:=j
 if j>=4{
  m=(j+frame)%4
  if j>=8 {m=(3-(j%4)+frame)%4}
 }""")
code = code.replace("if j < 2 {", "if j < 4 {")
code = code.replace("gpu.ProbeImage()", "gpu.ProbeRead()").replace("known = pixels", "known = slices.Clone(pixels)")
code = code.replace("stats.Different++", "stats.Different[m]++").replace("stats.Max", "stats.Max[m]")
code = code.replace("stats.Class48, stats.Class112, stats.Total = gpu.ProbeCounts()",
                    "stats.Draws[m],stats.Mixed[m],stats.Total[m]=gpu.ProbeDraws()")
assert "stats.Draws[m]" in code and "ProbeMode" in code and "range 12" in code and "j < 4" in code
(dest / "main.go").write_text(code, encoding="utf-8")
