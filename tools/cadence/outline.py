from pathlib import Path
import sys
base=Path(sys.argv[1]).resolve()
lab=Path(__file__).resolve().parent
dest=base/'mygo/measureframes'
dest.mkdir(exist_ok=True)
code=(lab/'outline.go.in').read_text(encoding='utf-8')
fixture=(lab/'main_windows.go').read_text(encoding='utf-8')
rows=fixture[fixture.index('type row struct'):fixture.index('type point struct')]
code=code.replace('// rows',rows)
if len(sys.argv)==2:
 code=code.replace('import (','''import (
 "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/gpu/d3d11"''')
 d=base/'mygo/internal/gpu/d3d11'
 (d/'probe_outline_windows.go').write_text('''package d3d11
func(o *Offscreen) ProbeImage()([]byte,error){p,_,e:=o.r.read();return p,e}
''',encoding='utf-8')
 code=code.replace('// gpu setup','''device,e:=d3d11.NewFrames(w,h)
 check(e);fmt.Println("adapter",device.Name(),device.Software());device.Release()
 gpu,err:=d3d11.NewOffscreen(w,h)
 check(err)
 defer gpu.Release()''')
 code=code.replace('// gpu compare','''var known []byte
       for n,m:=range []int{0,1,0,1,1,0}{
          m^=j&1
          if m==0{s.Glyphs=old}else{s.Glyphs=trim}
          start:=time.Now()
          elapsed,err:=gpu.Render(s)
          wall:=time.Since(start)
          check(err)
          if n<2{
            pixels,e:=gpu.ProbeImage()
            check(e)
            if n==0{known=slices.Clone(pixels)}else{
              if len(known)!=len(pixels){panic("size")}
              for i,p:=range known{d:=int(p)-int(pixels[i]);if d<0{d=-d};if d!=0{t.HardwareDiff++;t.MaxError=max(t.MaxError,d)}}
            }
          }else if elapsed>0{
            t.Times[m]=append(t.Times[m],elapsed.Microseconds())
            t.Wall[m]=append(t.Wall[m],wall.Microseconds())
          }
       }''')
(dest/'main.go').write_text(code,encoding='utf-8')
