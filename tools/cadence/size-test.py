"""Check temporary label-buffer variants against a pinned source tree."""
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
def build(work):
    ui=root/'mygo/ui'
    labels=ui/'text_label.go'
    orig=labels.read_text(encoding='utf-8')
    assert orig.count('scratch := &labels.scratch')==1
    runtime=ui/'runtime.go'
    engine=runtime.read_text(encoding='utf-8')
    assert engine.count('glyphRun        glyphRun')==1
    (work/'engine.go').write_text(engine.replace('glyphRun        glyphRun','glyphRun glyphRun; labelScratch []text.LabelGlyph'))
    variants={'plain':orig,
        'view':orig.replace('scratch := &labels.scratch','''scratch:=labels.scratch[:]
        if len(l.Runes)>len(scratch) {
            if p.rt.labelScratch==nil {p.rt.labelScratch=make([]text.LabelGlyph, math.MaxUint8)}
            scratch=p.rt.labelScratch
        }'''),
        'lazy':orig.replace('scratch [64]text.LabelGlyph // reused within this callback only','').replace('const capacity = len(labels.scratch)','const capacity = 64').replace('scratch := &labels.scratch','''scratch:=p.rt.labelScratch
        if len(scratch)<64 || len(scratch)<math.MaxUint8 && len(l.Runes)>len(scratch) {
            n:=64
            if len(l.Runes)>64 {n=math.MaxUint8}
            scratch=make([]text.LabelGlyph,n)
            p.rt.labelScratch=scratch
        }''')}
    for kind,s in variants.items():
        ov=work/(kind+'.json')
        mapping={str(root/'danmaku/size_overlay_test.go'):str(here/'capacity_rows.go.in')}
        if kind!='plain':
            f=work/(kind+'.go')
            f.write_text(s,encoding='utf-8')
            mapping.update({str(labels):str(f),str(runtime):str(work/'engine.go'),str(ui/'large_overlay_test.go'):str(here/'long_label.go.in')})
        ov.write_text(json.dumps({'Replace':mapping}))
        args=['go','test','-overlay='+str(ov),'-mod=readonly','-buildvcs=false']
        if kind!='plain':
            print(kind,run(*args,'-count=2','-run','^TestLongLabelPainter$','./mygo/ui').decode().strip(),flush=True)
        run(*args,'-c','-o',str(work/(kind+'.exe')),'./danmaku')
def measure(work):
    result={}
    for cycle in range(6):
        names=['plain','view','lazy'][::(1 if cycle<3 else -1)]
        i=cycle%3
        for name in names[i:]+names[:i]:
            for pat,n in [('^BenchmarkDriftScenes$/^(Tiny|Few)$','120ms'),('^BenchmarkDriftScenes$/^(Flow|Plain|Burst)$','300x'),('^BenchmarkDriftScenes$/^(Padded|Lyrics|Long|Wide|Staggered)$','25x'),('^BenchmarkFixedBurst$/^(Repeated|Small|Multiline)$','3x')]:
                out=run(str(work/(name+'.exe')),'-test.run=^$','-test.bench='+pat,'-test.benchtime='+n,'-test.benchmem').decode().splitlines()
                for line in out:
                    if not line.startswith('Benchmark'):continue
                    row=line.split()
                    result.setdefault(row[0],{}).setdefault(name,[]).append([float(row[row.index(k)-1]) for k in ['ns/op','B/op','allocs/op','glyphs']])
    for metric,data in sorted(result.items()):
        assert all(len(data[k])==6 for k in ('plain','view','lazy'))
        values=[[statistics.median(v) for v in zip(*data[k])] for k in ('plain','view','lazy')]
        print('size-bench',metric,json.dumps(values),flush=True)
        assert values[0][-1]==values[1][-1]==values[2][-1]
    assert len(result)==13
os.environ['GOMAXPROCS']='2'
with tempfile.TemporaryDirectory() as tmp:
    work=Path(tmp)
    build(work)
    measure(work)
