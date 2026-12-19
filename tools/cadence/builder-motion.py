"""Independent binaries, paired synthetic scenes, same data order on both sides."""
from pathlib import Path
import subprocess,sys,json,os,random,statistics
h=Path(__file__).resolve().parent
root,work=[Path(s).resolve() for s in sys.argv[1:3]]
work.mkdir(parents=True,exist_ok=True)
src=root/'mygo/internal'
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
test.write_text((h/'builder-motion.go.in').read_text().replace('// CLOCK',clock))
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
 if 'p' in v:
  d=d.replace('for _, g := range s.Glyphs[op.Start:op.End] {','glyphs := s.Glyphs[op.Start:op.End]\n for j := range glyphs {\n g:= &glyphs[j]')
  tr=tr.replace('for _, g := range s.Glyphs[start:end] {','glyphs := s.Glyphs[start:end]\n for i := range glyphs {\n g:= &glyphs[i]')
 if 'm' in v:
  assert 'p'in v
  d=d.replace('corners := false','corners := false; reshaped := false')
  d=d.replace('m := op.Transform.Mul(g.Transform)','reshaped = reshaped || !g.Transform.moves()\n m := op.Transform.Mul(g.Transform)')
  d=d.replace('case OpGlyphs:\n\t\t\t// The glyphs','case OpGlyphs:\n reshaped = op.Transform.Set && !op.Transform.moves()\n\t\t\t// The glyphs')
  d=d.replace('if corners || op.Kind != OpPopClip && Reshaped(s, op) {','if corners || reshaped || op.Kind != OpGlyphs && op.Kind != OpPopClip && Reshaped(s, op) {')
  g=g.replace('transformed := scene.Reshaped(s, op)','transformed := len(b.pushes)>0 && !b.encloses[b.pushes[len(b.pushes)-1]] && scene.Reshaped(s, op)')
 if 'f' in v:
  assert 'p'in v
  d=d.replace('corners := false','corners := false; reshaped := false')
  d=d.replace('m := op.Transform.Mul(g.Transform)','reshaped = reshaped || !g.Transform.moves()\n m := op.Transform.Mul(g.Transform)')
  d=d.replace('case OpGlyphs:\n\t\t\t// The glyphs','case OpGlyphs:\n reshaped = op.Transform.Set && !op.Transform.moves()\n\t\t\t// The glyphs')
  d=d.replace('if corners || op.Kind != OpPopClip && Reshaped(s, op) {','if op.Kind != OpGlyphs && op.Kind != OpPopClip && !corners {reshaped=Reshaped(s,op)};if corners || reshaped {')
  assert 'reshaped = op.Transform.Set' in d and d.count('reshaped = reshaped ||')==1
 if 'l'in v:
  g=g.replace('var lastKind float32','var lastKind float32\nvar prevColor scene.Color;var value [4]float32')
  g=g.replace('in.Color = straight(g.Color)','if g.Color !=prevColor {prevColor=g.Color;value=straight(g.Color)};in.Color=value',1)
 if 'r'in v:
  for axis in 'XY':
   g=g.replace('float32(math.Round(float64(g.'+axis+')))','roundGlyph(g.'+axis+')',1)
  g+="""
func roundGlyph(x float32)float32{
 if x==float32(int32(x)){return x}
 return float32(math.Round(float64(x)))
}
"""
 if 'c'in v:
  g=g.replace('in.Color = straight(g.Color)','in.Color = [4]float32{channel[g.Color.R],channel[g.Color.G],channel[g.Color.B],channel[g.Color.A]}',1)
  g+="""
var channel=func()(out [256]float32){for i:=range out{out[i]=float32(i)/255};return}()
"""
 if 'a'in v:
  orig='in.UV = [4]float32{float32(g.U) / aw, float32(g.V) / ah, float32(g.U+g.UW) / aw, float32(g.V+g.VH) / ah}'
  assert orig in g
  g=g.replace('var lastKind float32','var lastKind float32\nvar lastAtlas *scene.Atlas\nvar invX,invY float32')
  g=g.replace(orig,'''if a!=lastAtlas{
    lastAtlas=a;invX=0
    if a.W>0 && a.H>0 && a.W&(a.W-1)==0 && a.H&(a.H-1)==0 {invX=1/aw;invY=1/ah}
 }
 if invX!=0{'''+orig.replace(' / aw',' * invX').replace(' / ah',' * invY')+'''}else{'''+orig+'''}''',1)
 if 's'in v:
  one=g.index('prev := &b.Instances[len(b.Instances)-1]')
  two=g.index('b.Instances = append(b.Instances, in)',one)
  use=g[one:two]
  g=g[:one]+g[two:]
  g=g.replace('lastKind = kind','lastKind = kind\n'+use.rstrip(),1)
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
