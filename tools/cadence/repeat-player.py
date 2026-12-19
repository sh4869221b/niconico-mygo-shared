"""Compare repeated moving labels in the actual release player views, with diagnostic overlays only."""
from pathlib import Path
import sys, json
root,work=[Path(a).resolve() for a in sys.argv[1:3]]
def patch(file,old,new):
    src=file.read_text(encoding='utf-8')
    assert src.count(old)==1,(file,old,src.count(old))
    file.write_text(src.replace(old,new),encoding='utf-8')

ui=root/'mygo/ui/text_label.go'
probe=work/'probe.go'
probe.write_text(ui.read_text(encoding='utf-8'),encoding='utf-8')
patch(probe,'if labels.replay(repeated, stamp) {','''if labels.replay(repeated, stamp) {
 if l.Params.Align==text.Center {RepeatFixed++}else{RepeatScrolling++}''')
patch(probe,'type labelStamp struct {','var RepeatFixed,RepeatScrolling int\ntype labelStamp struct {')
for ov in ('entry-overlay.json','overlay.json'):
    f=work/ov
    obj=json.loads(f.read_text())
    obj['Replace'][str(ui)]=str(probe)
    f.write_text(json.dumps(obj),encoding='utf-8')
for basename in ('entry_test.go','player_test.go'):
    f=work/basename
    patch(f,'case "M":','''case "Q":step,burst=200,1500
        case "V":step,burst=200,160
        case "G","D","E":step,burst=200,640
        case "M":''')
    patch(f,'list = append(list, row{body, at, commands})','''if i>=8000/step {
        idx:=i-8000/step
        switch mode{
        case "V":body="88888888";commands=nil
        case "G":body="88888888";commands=nil;at+=int64(idx/50)*10
        case "E":body="88888888";commands=nil;at+=int64(idx/9)*10
        case "Q":body=fmt.Sprintf("弾幕 %04d",idx%5);commands=nil
        case "D":body=fmt.Sprintf("弾幕 %04d",idx);commands=nil
        }
    }
    list = append(list, row{body, at, commands})''')

test=work/'player_test.go'
patch(test,"Stage int; GlyphCapacity int;", "Stage int; GlyphCapacity,FlowHits,FixedHits int;")
patch(test,'last.GlyphCapacity = ui.GlyphCapacity','''last.GlyphCapacity = ui.GlyphCapacity
 last.FlowHits=ui.RepeatScrolling;last.FixedHits=ui.RepeatFixed
 ui.RepeatScrolling,ui.RepeatFixed=0,0''')
f=work/'entry_test.go'
patch(f,'"L", "H", "T", "S"','"L","H","V","G","E","Q","D"')
patch(f,'import (','import (\n "syscall"\n "unsafe"')
patch(f,'type entryVideo struct', '''var timerDLL=syscall.NewLazyDLL("kernel32.dll")
var timerProc=timerDLL.NewProc("QueryPerformanceCounter")
var timerRate=clicks(timerDLL.NewProc("QueryPerformanceFrequency"))
func clicks(proc *syscall.LazyProc)int64{
 var c int64
 ret,_,_:=proc.Call(uintptr(unsafe.Pointer(&c)))
 if ret==0 || c<=0{panic("counter")}
 return c
}
type entryVideo struct''')
patch(f,"var prev, peak, total, used int",'''var prev, peak, total, used int
 var totals [4]int
 var measures [][4]int64
 var pixels uint64=14695981039346656037
 var geom,images uint64=pixels,pixels
 var blocks=make(map[[5]uint16]uint64)
 var references int
 blend:=func(n uint64){geom=(geom^n)*1099511628211}
 cover:=func(n uint64){images=(images^n)*1099511628211}
 sum:=func(u uint64){pixels=(pixels^u)*1099511628211}
''')
patch(f,'f := rec.Frame(time.Duration(i) * time.Second / 60)','''ui.RepeatScrolling,ui.RepeatFixed=0,0
 st:=clicks(timerProc)
 f := rec.Frame(time.Duration(i) * time.Second / 60)
 ns:=(clicks(timerProc)-st)*1000000000/timerRate
 nsStart:=int64(i*rate*1000/60)
 if nsStart>=2100 && nsStart<4500{
  measures=append(measures,[4]int64{nsStart,int64(ui.RepeatScrolling),int64(ui.RepeatFixed),ns})
 }
 totals[0]+=ui.RepeatScrolling;totals[1]+=ui.RepeatFixed
 totals[2]=max(totals[2],ui.RepeatScrolling);totals[3]=max(totals[3],ui.RepeatFixed)
 // U/V may differ across identical runs after a repack. Check the
 // actual bitmaps, keyed only within the unmodified current scene.
 clear(blocks)
 blend(uint64(len(f.Glyphs)))
 cover(uint64(len(f.Glyphs)))
 for j:=range f.Glyphs{
  g:=&f.Glyphs[j]
  sum(uint64(math.Float32bits(g.X))|uint64(math.Float32bits(g.Y))<<32)
  sum(uint64(math.Float32bits(g.W))|uint64(math.Float32bits(g.H))<<32)
  sum(uint64(g.U)|uint64(g.V)<<16|uint64(g.UW)<<32|uint64(g.VH)<<48)
  flags:=uint64(g.Color.R)|uint64(g.Color.G)<<8|uint64(g.Color.B)<<16|uint64(g.Color.A)<<24|uint64(g.Wide)<<32
  if g.Colored{flags|=1<<48}
  if g.Subpixel{flags|=1<<49}
  if g.Thin{flags|=1<<50}
  sum(flags)
  blend(uint64(math.Float32bits(g.X))|uint64(math.Float32bits(g.Y))<<32)
  blend(uint64(math.Float32bits(g.W))|uint64(math.Float32bits(g.H))<<32)
  blend(uint64(g.UW)|uint64(g.VH)<<16)
  blend(flags)
  if g.Transform.Set{t.Fatal("unexpected transform")}
  a:=f.MaskAtlas
  key:=[5]uint16{g.U,g.V,g.UW,g.VH,0}
  if g.Colored||g.Subpixel {a=f.ColorAtlas;key[4]=1}
  digest,ok:=blocks[key]
  if !ok{
   if a==nil||int(g.U)+int(g.UW)>a.W||int(g.V)+int(g.VH)>a.H{t.Fatal("invalid atlas rectangle")}
   digest=14695981039346656037
   for k:=0;k<int(g.VH);k++{
    start:=((int(g.V)+k)*a.W+int(g.U))*a.BPP
    for _,b:=range a.Pix[start:][:int(g.UW)*a.BPP]{digest=(digest^uint64(b))*1099511628211}
   }
   blocks[key]=digest
   references++
  }
  cover(digest)
 }''')
patch(f,'"Samples": samples','"Samples": samples,"GlyphHash":fmt.Sprintf("%016x",pixels),"Timing":measures,"Hits":totals,"PainterSize":unsafe.Sizeof(ui.LabelPainter{}),"GeoHash":fmt.Sprintf("%016x",geom),"Pixels":fmt.Sprintf("%016x",images),"Reads":references')

# Compare masks in scene order and separate the glyph cache's physical slot
# from its bitmap. The reference is written only in RUNNER_TEMP.
patch(f,'"L","H","V","G","E","Q","D"','"L","H"')
patch(f,'import (','import (\n "os"\n "encoding/gob"\n "path/filepath"\n "bytes"')
patch(f,'var references int','''var references int
 type sampleTable struct{Order []uint64; Images map[uint64][]byte}
 filename:=filepath.Join(os.Getenv("RUNNER_TEMP"),fmt.Sprintf("glyph-%d-%s-%d.bin",width,kind,rate))
 reference:=os.Getenv("SAMPLE_FIRST")=="1"
 var saved sampleTable
 if reference{
   saved.Images=make(map[uint64][]byte)
 }else{
   in,err:=os.Open(filename);if err!=nil{t.Fatal(err)}
   if err=gob.NewDecoder(in).Decode(&saved);err!=nil{t.Fatal(err)}
   in.Close()
 }
 type sampleDiff struct {Index int; Clock int64; X,Y,W,H float32; RGBA [4]byte; Prior,Later string; Changed,Max int; Color,Subpixel bool}
 var mismatches,frames,altered,maxByte int
 var first []sampleDiff
 known:=make(map[uint64][]byte)
''')
patch(f,' clear(blocks)',''' startedWith:=mismatches
 clear(blocks)''')
patch(f,'   blocks[key]=digest','''   if _,ok:=known[digest];!ok{
    var rows []byte
    for k:=0;k<int(g.VH);k++{
      start:=((int(g.V)+k)*a.W+int(g.U))*a.BPP
      rows=append(rows,a.Pix[start:][:int(g.UW)*a.BPP]...)
    }
    known[digest]=rows
    if reference{saved.Images[digest]=rows}
   }
   blocks[key]=digest''')
patch(f,'  cover(digest)\n }','''  cover(digest)
  if reference{
   saved.Order=append(saved.Order,digest)
  }else{
   before:=saved.Order[used+j]
   x,y:=saved.Images[before],known[digest]
   if !bytes.Equal(x,y){
    if len(x)!=len(y){t.Fatal("image shape changed")}
    mismatches++
    change,worst:=0,0
    for idx,v:= range x{
      d:=int(v)-int(y[idx]);if d<0{d=-d}
      if d!=0{change++}
      worst=max(worst,d)
    }
    altered+=change
    maxByte=max(maxByte,worst)
    if len(first)<6{
     first=append(first,sampleDiff{j,nsStart,g.X,g.Y,g.W,g.H,[4]byte{g.Color.R,g.Color.G,g.Color.B,g.Color.A},fmt.Sprintf("%016x",before),fmt.Sprintf("%016x",digest),change,worst,g.Colored,g.Subpixel})
    }
   }
  }
 }
 if startedWith!=mismatches{frames++}''')
patch(f,'data, err := json.Marshal','''if reference{
 out,err:=os.Create(filename);if err!=nil{t.Fatal(err)}
 if err=gob.NewEncoder(out).Encode(&saved);err!=nil{t.Fatal(err)}
 if err=out.Close();err!=nil{t.Fatal(err)}
 }
 if used!=len(saved.Order){t.Fatal("glyph count changed")}
 data, err := json.Marshal''')
patch(f,'"Reads":references','"Reads":references,"Diff":[4]int{mismatches,frames,altered,maxByte},"FirstDiff":first,"Base":reference')
