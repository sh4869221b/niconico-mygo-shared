from pathlib import Path
import subprocess
import sys,json,statistics,tempfile,os,hashlib
here=Path(__file__).resolve().parent
root=Path(sys.argv[1]).resolve()
def run(*args,**cfg):
 try:return subprocess.check_output(args,cwd=root,**cfg)
 except subprocess.CalledProcessError as e:
    print(e.stdout.decode(errors="replace")[-900:],flush=True)
    raise
def batch(work,reference,candidate):
 values={}
 orig=root/'mygo'/'internal'/'text'/'label.go'
 assert hashlib.sha256(orig.read_bytes().replace(b'\r\n',b'\n')).hexdigest()=="5836a5656abe3693353192e47ddb252720a7fb81b04696f9653a2a991409adfd"
 for name,src in [('before',reference),('after',candidate)]:
    mapping={str(root/'mygo/ui/space_overlay_test.go'):str(here/'fixture_ui.go.in'),str(root/'danmaku/space_overlay_test.go'):str(here/'fixture_rows.go.in')}
    if src:mapping[str(orig)]=str(src)
    ov=work/(name+'.json')
    ov.write_text(json.dumps({'Replace':mapping}))
    args=['go','test','-overlay='+str(ov),'-mod=readonly','-buildvcs=false']
    ui=run(*args,'-run','^TestClippedSpaces$','-count=1','-v','./mygo/ui').decode().splitlines()
    rows=[line.split()[1:] for line in ui if line.startswith("view ")]
    print(name,len(rows),"glyphs",sum(int(row[5]) for row in rows),flush=True)
    assert len(rows)==864 and sum(int(row[5]) for row in rows)>1000
    values[name]=rows
    run(*args,'-c','-o',str(work/(name+'.exe')),'./danmaku')
 for col,label in [(5,'counts'),(6,'placement'),(7,'pixels')]:
    diffs=sum(a[col]!=b[col] for a,b in zip(values['before'],values['after']))
    print(label,"differences",diffs,flush=True)
    assert not diffs
 result={}
 for cycle in range(7):
    for name in (('before','after') if cycle%2==0 else ('after','before')):
       for pat,n in [('^BenchmarkDriftScenes$', '170ms'),('^BenchmarkFixedBurst$/^(Spaced|Small)$','2x')]:
         out=run(str(work/(name+'.exe')),'-test.run=^$','-test.bench='+pat,'-test.benchtime='+n,'-test.benchmem').decode().splitlines()
         for line in out:
            if not line.startswith('Benchmark'):continue
            row=line.split()
            result.setdefault(row[0],{}).setdefault(name,[]).append([int(row[row.index(k)-1]) for k in ['ns/op','B/op','allocs/op']])
 for metric,data in result.items():
    assert len(data['before'])==7 and len(data['after'])==7
    print('native-median',metric,*[[statistics.median(v) for v in zip(*data[k])] for k in ('before','after')],flush=True)
 assert len(result)==9
os.environ['GOMAXPROCS']='2'
with tempfile.TemporaryDirectory() as tmp:batch(Path(tmp),None,here/'visible.go.in')
