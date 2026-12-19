"""Check per-operation glyph copies against a pinned source tree."""
from pathlib import Path
import subprocess
import sys,json,statistics,tempfile,os
here=Path(__file__).resolve().parent
root=Path(sys.argv[1]).resolve()
def run(*args,**cfg):
    try:return subprocess.check_output(args,cwd=root,**cfg)
    except subprocess.CalledProcessError as e:
        print(e.stdout.decode(errors="replace")[-900:],flush=True)
        raise

src=(root/'mygo/ui/text_label.go').read_text(encoding='utf-8')
types="""// A hit must match the exact layout, device placement, raster mode and
// colors of an earlier label in the same glyph operation.
type labelStamp struct {
    layout *text.Layout
    x,y,width,opacity float32
    fill,stroke scene.Color
    opaque bool
}

type labelCopy struct {
    stamp labelStamp
    begin,end int32
}

"""
body="""// replay appends all passes in order, even for translucent labels.
// A new clip or any intervening paint starts a different operation.
func (labels *LabelPainter) replay(e *labelCopy, k labelStamp) bool {
    s:=labels.p.s
    n:=len(s.Ops)
    if n==0 || n!=labels.last || e.stamp!=k{return false}
    op:=&s.Ops[n-1]
    if e.begin<op.Start || e.end>op.End || int(op.End)!=len(s.Glyphs){return false}
    s.Glyphs=append(s.Glyphs,s.Glyphs[e.begin:e.end]...)
    op.End=int32(len(s.Glyphs))
    return true
}

"""
access="""var repeated *labelCopy
    var stamp labelStamp
    if l.Params.Align==text.Center && len(l.Runes)>0 && len(p.s.Glyphs)>=128 {
        // Spread common row heights over the table. Collisions always
        // fall through to the ordinary lookup unless the full key matches.
        key := math.Float32bits(r.Y)*0x9e3779b9>>SHIFT ^ uint32(l.Runes[len(l.Runes)-1])
        repeated=&labels.recent[key%uint32(len(labels.recent))]
        stamp=labelStamp{l,r.X,r.Y,stroke.width,p.opacity,fill.scene(),stroke.color.scene(),p.opaque}
        if labels.replay(repeated,stamp){return true}
    }
    """
s=src.replace('// LabelPainter collects',types+'// LabelPainter collects').replace('type LabelPainter struct {','type LabelPainter struct {\n recent [SIZE]labelCopy')
s=s.replace('// paintCachedLabel looks',body+'// paintCachedLabel looks').replace('shade := text.ShadeOf',access+'shade := text.ShadeOf').replace('// Only extend our own last op','''if repeated!=nil { *repeated=labelCopy{stamp,begin,end} }
        // Only extend our own last op''')

def build(work):
    ui=root/'mygo/ui'
    for n in (0,64,128):
        name='plain' if not n else 'c'+str(n)
        core=s.replace('SIZE',str(n)).replace('SHIFT',str(32-(n.bit_length()-1))) if n else src
        f=work/(name+'.go')
        f.write_text(core,encoding="utf-8")
        mapping={str(ui/'text_label.go'):str(f),str(root/'danmaku/native_mix_trial_test.go'):str(here/'mix_test.go.in'),str(root/'danmaku/landing_trial_test.go'):str(here/'capacity_rows.go.in')}
        ov=work/(name+'.json')
        ov.write_text(json.dumps({'Replace':mapping}))
        run('go','test','-overlay='+str(ov),'-mod=readonly','-buildvcs=false','-c','-o',str(work/(name+'.exe')),'./danmaku')
        if not n: continue
        core=core.replace('s:=labels.p.s','if !ReplayEnabled{return false};s:=labels.p.s').replace('op.End=int32(len(s.Glyphs))','ReplayCount++;op.End=int32(len(s.Glyphs))')
        assert core.count('ReplayEnabled')==core.count('ReplayCount')==1
        f.write_text(core+chr(10)+'var ReplayEnabled bool;var ReplayCount int'+chr(10),encoding='utf-8')
        mapping[str(ui/'replay_trial_test.go')]=str(here/'replay_ui.go.in')
        ov.write_text(json.dumps({'Replace':mapping}))
        print(name,run('go','test','-v','-count=1','-overlay='+str(ov),'-mod=readonly','-buildvcs=false','-run','^TestReplayedGlyphs$','./mygo/ui').decode(),flush=True)
def measure(work):
    result={}
    for cycle in range(6):
        names=['plain','c64','c128'][::(1 if cycle<3 else -1)]
        i=cycle%3
        for name in names[i:]+names[:i]:
            for pat,n in [('^BenchmarkDriftScenes$/^(Tiny|Few)$','120ms'),('^BenchmarkDriftScenes$/^(Flow|Plain|Burst)$','300x'),('^BenchmarkNativeMix$/^(L|M|H|X|R|F|J|W|Y|Z)$','40x')]:
                out=run(str(work/(name+'.exe')),'-test.run=^$','-test.bench='+pat,'-test.benchtime='+n,'-test.benchmem').decode().splitlines()
                for line in out:
                    if not line.startswith('Benchmark'):continue
                    row=line.split()
                    result.setdefault(row[0],{}).setdefault(name,[]).append([float(row[row.index(k)-1]) for k in ['ns/op','B/op','allocs/op','glyphs']])
    for metric,data in sorted(result.items()):
        assert all(len(data[k])==6 for k in ('plain','c64','c128'))
        values=[[statistics.median(v) for v in zip(*data[k])] for k in ('plain','c64','c128')]
        print('size-bench',metric,json.dumps(values),flush=True)
        assert values[0][-1]==values[1][-1]==values[2][-1]
    assert len(result)==15
os.environ['GOMAXPROCS']='2'
with tempfile.TemporaryDirectory() as tmp:
    work=Path(tmp)
    build(work)
    measure(work)
