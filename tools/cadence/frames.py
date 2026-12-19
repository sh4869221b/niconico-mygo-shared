"""Install only into an isolated copy for a direct offscreen comparison."""
from pathlib import Path
import sys
root=Path(sys.argv[1]).resolve()
lab=Path(__file__).resolve().parent
folder=root/"mygo"/"measureframes"
folder.mkdir()
d=root/"mygo/internal/gpu/d3d11"
p=d/"d3d11.go"
s=p.read_text(encoding="utf-8")
assert s.count("cl := bt.Classes()")==1
s=s.replace("cl := bt.Classes()", """cl := bt.Classes()
 if (cl==48||cl==112)&&!Specialize {cl=126}
""")
assert s.count("if cl&^s.classes != 0 {")==1
s=s.replace("if cl&^s.classes != 0 {","if (s.classes==48||s.classes==112)&&cl!=s.classes {continue};if cl&^s.classes != 0 {")
p.write_text(s,encoding="utf-8")
(d/"frames_probe_windows.go").write_text((lab/"frames-probe.go.in").read_text(encoding='utf-8'),encoding="utf-8")
source=(lab/"main_windows.go").read_text(encoding='utf-8')
rows=source[source.index("type row struct"):source.index("type point struct")]
rows=rows.replace('case "H":','case "H","T":').replace('if i%7 == 1 {','if i%7 == 1 && mode!="T" {')
(folder/"main_windows.go").write_text((lab/"frames.go.in").read_text(encoding='utf-8').replace("// rows",rows),encoding="utf-8")
