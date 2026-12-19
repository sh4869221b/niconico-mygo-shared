"""Independent binaries, paired synthetic scenes, same data order on both sides."""
from pathlib import Path
import subprocess,sys,json,os,random,statistics
h=Path(__file__).resolve().parent
root,work=[Path(s).resolve() for s in sys.argv[1:3]]
work.mkdir(parents=True,exist_ok=True)
src=root/'mygo/internal'
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip()=='a37dc7f816922b75a9bd8e600d879bfa19dc5f92'
for name in ('damage.go','transform.go'):
 f=src/'scene'/name
 f.write_bytes(f.read_bytes().replace(b'\r\n',b'\n'))
raw=(h/'shape-preview.patch').read_bytes().replace(b'\r\n',b'\n')
subprocess.run(['git','-c','core.autocrlf=false','apply','--no-index','--unidiff-zero','--whitespace=error','-'],cwd=root,input=raw,check=True)
for n,v in {'damage.go':'c65c435bab64525b4504f4ebf89ea217f8f2dd7d','transform.go':'78d57ec2929c4c999d5c1bc34bed257a6a3c65b3','damage_test.go':'994f846a97723e7433f094ebff8c4a789a9c5fc6'}.items():
 assert subprocess.check_output(['git','hash-object','--no-filters',str(src/'scene'/n)],cwd=root,text=True).strip()==v

if os.name=='nt':
 clock="""
var dll=syscall.NewLazyDLL("kernel32.dll")
var tick=dll.NewProc("QueryPerformanceCounter")
var rate=rawTick(dll.NewProc("QueryPerformanceFrequency"))
func rawTick(p *syscall.LazyProc) int64{var t int64;result,_,_:=p.Call(uintptr(unsafe.Pointer(&t)));if result==0||t<=0{panic("bad clock")};return t}
func counter()int64{return rawTick(tick)}
func nanos(t int64)int64{return t*1000000000/rate}
"""
else:
 clock="""
func counter()int64{var t syscall.Timespec;_,_,e:=syscall.Syscall(syscall.SYS_CLOCK_GETTIME,3,uintptr(unsafe.Pointer(&t)),0);if e!=0{panic(e)};return t.Nano()}
func nanos(t int64)int64{return t}
"""
test=work/'motion_test.go'
test.write_text((h/'steady-motion.go.in').read_text().replace('// CLOCK',clock))
def version(v):
 stage=work/v
 stage.mkdir(exist_ok=True)
 repl={str(src/'gpu/motion_test.go'):str(test)}
 def record(name,data):
  dst=stage/Path(name).name
  dst.write_text(data)
  repl[str(src/name)]=str(dst)
 d=(src/'scene/damage.go').read_text().replace('if g.Colored {','if g.Colored || g.Subpixel {')
 tr=(src/'scene/transform.go').read_text()
 g=(src/'gpu/gpu.go').read_text()
 if 'f'in v:
  a=d.index('\tpre := 0')
  b=d.index('\t\tfor i := pre; i < n-suf; i++ {',a)
  old=d[a:d.index('\td.damage = d.damage[:0]',a)]
  middle=d[d.index('\td.damage = d.damage[:0]',a):d.index('\t} else {',d.index('\td.damage = d.damage[:0]',a))]
  middle=middle.replace('for k := pre; k < n-suf; k++ {','d.n = n\n  for k := range n {')
  d=d[:a]+middle+'\n } else {\n'+old+d[b:]
 if 'x'in v:
  assert d.count('if x := ga[k]; x != *g {')==1
  d=d.replace('if x := ga[k]; x != *g {','if ga[k] != *g {\n x:=ga[k]')
 if 'y' in v:
  d=d.replace('at := image.Rect(int(g.U)','if len(rects)==0 {continue}\n at := image.Rect(int(g.U)')
 if 'z' in v:
  d=d.replace('rects := maskRects','if len(maskRects)==0 && len(colorRects)==0 {continue}\n rects := maskRects')
 if 'u' in v:
  a=d.index('if x := ga[k]; x != *g {')
  b=d.index('rects := maskRects',a)
  d=d[:a]+"""if ga[k]!=*g{
    if ga[k].Wide==g.Wide{return false}
    a:=ga[k]
    a.Wide=g.Wide
    if a!=*g{return false}
   }
   if d.Wide && !d.sameWide(ga[k].Wide,s,g.Wide){return false}
   """+d[b:]
 record('scene/damage.go',d)
 record('scene/transform.go',tr)
 record('gpu/gpu.go',g)
 ov=stage/'overlay.json'
 ov.write_text(json.dumps(dict(Replace=repl)))
 exe=stage/'benchmark.exe'
 subprocess.run(['go','test','-c','-mod=readonly','-buildvcs=false','-overlay',ov,'-o',exe,'./mygo/internal/gpu'],cwd=root,check=True)
 proc=subprocess.run([exe,'-test.run=^Test(Glyph|Growing|Motion)'],text=True,capture_output=True)
 if proc.returncode:print(proc.stdout+proc.stderr);sys.exit(1)
 return exe
variants=sys.argv[3].split(',')
bin={v:version(v) for v in variants}
seq=variants[:]
random.Random(873).shuffle(seq)
ref={}
for cycle in range(int(sys.argv[4])):
 order=seq[cycle%len(seq):]+seq[:cycle%len(seq)]
 if (cycle//len(seq))%2:order=order[::-1]
 for pos,v in enumerate(order):
  r=subprocess.run([bin[v],'-test.v','-test.run=^TestMotionPreparation$'],text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
  if r.returncode:print(r.stdout);sys.exit(1)
  rows=[l for l in r.stdout.splitlines()if l.startswith('STEP ')]
  assert len(rows)==6
  for row in rows:
   _,name,key,values=row.split(' ',3)
   assert ref.setdefault(name,key)==key,(name,key,ref[name])
   m=[[int(t)for t in col.split()] for col in values[1:-1].split('] [')]
   assert all(len(vals)==60 for vals in m)
   def med(v):return int(statistics.median(v))
   def p95(v):return sorted(v)[56]
   pair=[x+y for x,y in zip(*m[:2])]
   print('STEP',v,cycle,pos,name,key,*map(med,m),med(pair),p95(pair))
  sys.stdout.flush()
