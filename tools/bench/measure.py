"""Run in a shared checkout at #57 or its successor. Test binary only."""
import json, subprocess, tempfile, sys
from pathlib import Path
here = Path(__file__).resolve().parent
root = Path.cwd()
with tempfile.TemporaryDirectory() as d:
    tmp = Path(d)
    edits = {}
    def source(path, body):
        out = tmp / Path(path).name
        out.write_text(body, encoding="utf8")
        edits[str(root / path)] = str(out)
    source("mygo/internal/text/probe.go",'''package text
func (s *System) ProbeStats() (uint64,int,int) {return s.LayoutsMade(), len(s.layouts), s.layoutBytes}
''')
    source("mygo/ui/recstats.go",'''package ui
func (r *Recorder) ProbeStats() (uint64,int,int) {return r.rt.text.ProbeStats()}
''')
    source("danmaku/measure_probe_test.go",(here/"measure.go.in").read_text(encoding='utf8'))
    source("danmaku/alternatives_test.go",(here/"alternatives.go.in").read_text(encoding="utf8"))
    source("danmaku/interval_test.go",(here/"interval.go.in").read_text(encoding="utf8"))
    if "heldRows" not in (root/"danmaku/overlay.go").read_text(encoding="utf8"):
        path=tmp/"measure_probe_test.go"
        path.write_text(path.read_text().replace("+float64(cap(d.heldRows))*4",""))
    if sys.argv[1]!="normal":
        orig=(root/"danmaku/overlay.go").read_text(encoding="utf8")
        assert "len(d.Active) >= 1024" in orig
        source("danmaku/overlay.go",orig.replace("len(d.Active) >= 1024","len(d.Active) >= "+str(int(sys.argv[1]))))
    ov=tmp/"overlay.json"
    ov.write_text(json.dumps({"Replace":edits}),encoding='utf8')
    subprocess.run(["go","test","-overlay",str(ov),"-run","^TestProbe","./danmaku",*sys.argv[2:]],check=True)
