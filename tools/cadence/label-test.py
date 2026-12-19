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
 # Keep DirectWrite, fonts, scale and renderer initialization identical.
 candidate=candidate.read_text(encoding='utf-8')
 original=orig.read_text(encoding='utf-8')
 begin=candidate.index('func (s *System) CachedLabel')
 end=candidate.index('// CenterLabel',begin)
 replacement=candidate[begin:end].replace('CachedLabel(', 'visibleLabel(',1)
 a=original.index('{',original.index('func (s *System) CachedLabel'))+1
 combined=original[:a]+"""
 if UseVisibleProbe {return s.visibleLabel(dst,line,box,clip,scale,width,shade,opaque)}
 """+original[a:]+"\nvar UseVisibleProbe bool\n"+replacement
 (work/'live.go').write_text(combined,encoding='utf-8')
 mapping={str(root/'mygo/ui/space_overlay_test.go'):str(here/'fixture_ui.go.in'),str(orig):str(work/'live.go')}
 ov=work/'live.json'
 ov.write_text(json.dumps({'Replace':mapping}))
 exe=work/'ui.exe'
 run('go','test','-overlay='+str(ov),'-mod=readonly','-buildvcs=false','-c','-o',str(exe),'./mygo/ui')
 for order in ('AABBA','BBAAB'):
    ui=run(str(exe),'-test.run=^TestClippedSpaces$','-test.count=1','-test.v',env=dict(os.environ,SPACE_ORDER=order)).decode().splitlines()
    rows=[line.split()[1:] for line in ui if line.startswith("view ")]
    print('capture',order,len(rows),"glyphs",sum(int(row[5]) for row in rows),flush=True)
    assert len(rows)==864*len(order) and sum(int(row[5]) for row in rows)>1000
    for i,name in enumerate(order):
        values[order+str(i)]=rows[864*i:864*(i+1)]
 from collections import Counter
 errors=[]
 for order in ('AABBA','BBAAB'):
  for step in range(5):
    key=order+str(step)
    counts=Counter()
    fields=Counter()
    examples=[]
    for a,b in zip(values[order+'1'],values[key]):
       assert a[:5]==b[:5]
       for col,label in [(5,'counts'),(6,'placement'),(7,'pixels')]:
           if a[col]!=b[col]:counts[label]+=1
       if a[6]!=b[6]:
           for j,(g,h) in enumerate(zip(a[8].split(';'),b[8].split(';'))):
              if g==h:continue
              for label,v,w in zip('x y w h uw vh r g b a wide colored subpixel thin transformed'.split(),g.split(','),h.split(',')):
                  if v!=w:fields[label]+=1
              if len(examples)<3:examples.append([a[:5],j,g,h])
    print('native-diff',key,dict(counts),dict(fields),examples,flush=True)
    if step>1 and counts: errors.append((key,dict(counts)))
 print("warm comparisons with differences",errors,flush=True)
 if errors:raise SystemExit(1)
os.environ['GOMAXPROCS']='2'
with tempfile.TemporaryDirectory() as tmp:batch(Path(tmp),None,here/'visible.go.in')
