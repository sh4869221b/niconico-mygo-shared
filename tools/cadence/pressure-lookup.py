"""Compare the three first-pass implementations without changing atlas growth."""
from pathlib import Path
import json,sys,itertools,os,subprocess
h=Path(__file__).resolve().parent
root,p=(Path(v).resolve() for v in sys.argv[1:3])
p.mkdir(parents=True,exist_ok=True)
source=Path(sys.argv[3]) if len(sys.argv)>3 else h/'direct.go.in'
def make(mode):
 files={}
 def put(name,s):
  path=p/(str(mode)+'-'+Path(name).name)
  path.write_text(s,encoding='utf-8')
  files[str(root/name)]=str(path)
 def get(name):return (root/name).read_text(encoding='utf-8')
 def one(s,old,new):
  assert s.count(old)==1,old
  return s.replace(old,new)
 name='mygo/internal/text/raster.go'
 s=get(name)
 s=one(s,'s.rooms++','s.rooms++; Probe[0]++')
 s=one(s,'s.full[i] = true','Probe[1+i]++;s.full[i] = true')
 s+='\nvar Probe [3]int\n'
 if mode in (2,3):
  other='mygo/internal/text/layout.go'
  z=get(other)
  if mode==2:
   z=one(z,'outGlyphs map[glyphKey]struct{}','omitted atlasEntry\n outGlyphs map[glyphKey]struct{}')
   s+='\nfunc (s *System) omittedLabel(k glyphKey) *atlasEntry { if _,out:=s.outGlyphs[k];out&&s.rooms==0{return &s.omitted};return nil }\n'
  else:
   z=one(z,'outGlyphs map[glyphKey]struct{}','outGlyphs map[glyphKey]*atlasEntry')
   s=one(s,'s.outGlyphs = map[glyphKey]struct{}{}','s.outGlyphs = map[glyphKey]*atlasEntry{}')
   s=one(s,'s.outGlyphs[key] = struct{}{}','s.outGlyphs[key] = e')
   s+='\nfunc (s *System) omittedLabel(k glyphKey) *atlasEntry { if s.rooms==0{return s.outGlyphs[k]};return nil }\n'
  put(other,z)
  s=one(s,'if edge == nil {\n\t\treturn nil, nil\n\t}',"""if edge == nil {
    edge=s.omittedLabel(key)
    if edge==nil{return nil,nil}
    hint=nil
  }""")
  s=one(s,'fill := s.glyphs[fillKey]','fill := s.glyphs[fillKey];if fill==nil {return edge,s.omittedLabel(fillKey)}')
  s=one(s,"if hint != nil && fill != nil {","if hint != nil {")
 if mode==1:
  other='mygo/internal/text/label.go'
  z=get(other)
  z=one(z,'out := dst[:0]','var missing atlasEntry\n out := dst[:0]')
  z=one(z,'if edge == nil {\n\t\t\treturn nil, false\n\t\t}',"""if edge==nil{
   if _,out:=s.outGlyphs[key];!out || s.rooms!=0 {return nil,false}
   edge=&missing
   fillKey:=key;fillKey.stroke=0
   e=s.glyphs[fillKey]
  }""")
  z=one(z,'if e == nil {\n\t\t\t\treturn nil, false\n\t\t\t}',"""if e==nil{
   fillKey:=key;fillKey.stroke=0
   if _,out:=s.outGlyphs[fillKey];!out || s.rooms!=0 {return nil,false}
   e=&missing
  }""")
  put(other,z)
 put(name,s)
 put('mygo/ui/pressure.go','''package ui
import "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/text"
func TakeProbe() [3]int {p:=text.Probe;text.Probe=[3]int{};return p}
''')
 test=source.read_text(encoding='utf-8')
 test=one(test,'count, err := strconv.Atoi(raw)','raw, pixels, _ := strings.Cut(raw,"@");width, err:=strconv.Atoi(pixels);if err!=nil{t.Fatal(spec)};height:=width*9/16;count, err := strconv.Atoi(raw)')
 test=test.replace('W: 960, H: 540','W: float32(width), H: float32(height)').replace('Width: 960, Height: 540','Width: width, Height: height')
 test=one(test,'var times [60]int64','var totals [8]int;var times [60]int64')
 test=one(test,'if frame < 60 {','''p:=ui.TakeProbe()
 if p[0]>0{totals[3+4*(frame/60)]++}
 for i:=range p{totals[i+4*(frame/60)]+=p[i]}
 if frame==119 {fmt.Println("PRESS",spec,totals,f.MaskAtlas.W,f.ColorAtlas.W)}
 if frame < 60 {''')
 test=test.replace('case "five":','case "noblank":body="弾幕000"+strconv.Itoa(i%5)\ncase "ascii": body="AB 000"+strconv.Itoa(i%5)\ncase "oneof":body="弾幕 0000"\ncase "still":body="弾幕 000"+strconv.Itoa(i%5)\ncase "five":')
 test=test.replace('start := qpc()', 'if kind=="still"{ms=4100};start := qpc()')
 put('danmaku/direct_test.go',test)
 cfg=p/(str(mode)+'.json')
 cfg.write_text(json.dumps({'Replace':files}))
 return cfg
if __name__=='__main__':
 cases=os.environ['CASES'].split(',')
 ref={}
 exes=[]
 for mode in range(4):
  cfg=make(mode)
  exe=p/(str(mode)+'.exe')
  subprocess.run(['go','test','-mod=readonly','-buildvcs=false','-overlay',cfg,'-c','-o',exe,'./danmaku'],cwd=root,check=True)
  exes.append(exe)
  if os.getenv('CROSS'):continue
  smoke=subprocess.run([exe,'-test.run=^TestDirectLabelTimes$','-test.v'],cwd=p,env={**os.environ,'CASES':'five:1500@960'},stdout=subprocess.PIPE,encoding='utf-8',check=True)
  assert 'PASS' in smoke.stdout
 if os.getenv('CROSS'):sys.exit(0)
 # Each build occupies every rank; run in both directions.
 for i in range(int(os.environ.get('ROUNDCOUNT','8'))):
  for j in range(4):
   m=(i + (1 if i%8<4 else -1)*j)%4
   proc=subprocess.run([exes[m],'-test.run=^TestDirectLabelTimes$','-test.v'],cwd=p,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,encoding='utf-8',errors='replace')
   if proc.returncode:print(proc.stdout[-1200:]);sys.exit(1)
   steps=[l for l in proc.stdout.splitlines()if l.startswith('STEP ')]
   press=[l for l in proc.stdout.splitlines()if l.startswith('PRESS ')]
   assert len(steps)==len(press)==len(cases)
   for case,line,obs in zip(cases,steps,press):
    name,key,rest=line.split(" ",3)[1:]
    assert case==name==obs.split()[1]
    times,glyphs=[[int(x)for x in s.split()] for s in rest[1:-1].split('] [')]
    assert len(times)==len(glyphs)==60 and min(times)>0
    metrics=list(map(int,obs.replace('[','').replace(']','').split()[2:]))
    assert len(metrics)==10
    if case not in ref:ref[case]=(key,glyphs)
    if ref[case]!=(key,glyphs):print('DIFFER',i,m,case,ref[case][0],key)
    print("STEP",m,i,j,case,key,','.join(map(str,times)),','.join(map(str,glyphs)),','.join(map(str,metrics)))
   sys.stdout.flush()
