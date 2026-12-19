"""Compare both texture sync implementations on the exact same recorded scenes."""
from pathlib import Path
import subprocess,json,sys
h=Path(__file__).resolve().parent
app=sys.argv[1]
local,src,work=[Path(s).resolve() for s in sys.argv[2:]]
subprocess.run([sys.executable,h/'player.py',app,local,src,work],check=True)
subprocess.run([sys.executable,h/'repeat-player.py',src,work],check=True)
d=src/'mygo/internal/gpu/d3d11/d3d11.go'
u=src/'mygo/ui/d3d11_testframes_windows.go'
s=d.read_text(encoding='utf-8')
old=subprocess.check_output(['git','show','HEAD:mygo/internal/gpu/d3d11/d3d11.go'],cwd=src,text=True,encoding='utf-8')
key='func (r *Renderer) syncAtlas('
old=old[old.index(key):]
old=old[:old.index('\n}')+2]
old=old.replace(key,key.replace('syncAtlas','syncLegacy')).replace('if err := r.newTexture','LegacyCreates++; if err := r.newTexture')
assert old.count('LegacyCreates')==1
new=s[s.index(key):]
new=new[:new.index('\n}')+2]
instrument=new.replace('if a == nil {','if UseLegacy {return r.syncLegacy(t,a,format)}; if a == nil {').replace('if err := r.newTexture','NewCreates++; if err := r.newTexture').replace('if full {','if full {NewUpdates++;')
assert all(instrument.count(v)==1 for v in ['UseLegacy','NewCreates','NewUpdates'])
s=s.replace(new, instrument)+'\nvar UseLegacy bool\nvar LegacyCreates,NewCreates,NewUpdates int\n'+old+'\n'
(work/'sync.go').write_text(s,encoding='utf-8')
(work/'duo.go').write_text(u.read_text(encoding='utf-8')+'''
func UseLegacy(mode bool) {
 d3d11.UseLegacy=mode
}
func CollectAtlasChanges()(int,int,int) {
 a,b,c:=d3d11.LegacyCreates,d3d11.NewCreates,d3d11.NewUpdates
 d3d11.LegacyCreates,d3d11.NewCreates,d3d11.NewUpdates=0,0,0
 return a,b,c
}
''',encoding='utf-8')
probe=work/'entry_test.go'
s=probe.read_text(encoding='utf-8')
s=s[:s.index('var prev, peak')]
s=s.replace('"encoding/json"','"bytes";"crypto/sha256";"runtime"').replace('"math"','')
s=s.replace('memory video. It does not decode, submit, present or read a GPU surface.','memory video. Both renderers draw the identical recorded scene offscreen.')
s=s.replace('{"L","H","V","G","E","Q","D"}','{"L","H","Q","W","T"}')
s=s.replace('testMixedReleaseEntry(t, width, kind, rate)','if width==960 || (kind=="Q"||kind=="H") && rate==2{testMixedReleaseEntry(t, width, kind, rate)}')
s=s.replace('stream, err := ui.NewVideoPlayer','runtime.LockOSThread();defer runtime.UnlockOSThread(); stream, err := ui.NewVideoPlayer')
s+="""
 height:=width*9/16
 old,err:=ui.NewTestFrames(width,height)
 if err!=nil{t.Fatal(err)}
 defer old.Release()
 newr,err:=ui.NewTestFrames(width,height)
 if err!=nil{t.Fatal(err)}
 defer newr.Release()
 if old.Name()!=newr.Name(){t.Fatal("adapter mismatch")}
 oldPix,newPix:=make([]byte,width*height*4),make([]byte,width*height*4)
 total,active,delta:=0,0,0
 var skipped int
 digest:=sha256.New()
 for i:=0;i<=270/rate;i++{
    f:=rec.Frame(time.Duration(i)*time.Second/60)
    tick:=i*rate
    if tick>0 && tick<177 && tick%30!=0 && tick!=126{skipped++;continue}
    if tick>=215 && tick%6!=0{skipped++;continue}
    for j:=0;j<2;j++{
      legacy:=(i+j)%2==0
      ui.UseLegacy(legacy)
      r,p:=newr,newPix
      if legacy{r,p=old,oldPix}
      if err:=r.Draw(f);err!=nil{t.Fatal(err)}
      if err:=r.Read(p,width,height);err!=nil{t.Fatal(err)}
    }
    if !bytes.Equal(oldPix,newPix){
      mismatched:=0
      for k:=range oldPix{if oldPix[k]!=newPix[k]{mismatched++}}
      if delta<4{fmt.Println("PROBE pixel-mismatch",width,kind,rate,tick,mismatched)}
      delta++
    }
    total++
    active+=len(overlay.Active)
    digest.Write(oldPix)
 }
 c0,c1,u:=ui.CollectAtlasChanges()
 fmt.Printf("STEP duo %d %s %d %d %d %d %d %d %d %d %x\\n",width,kind,rate,total,skipped,active,c0,c1,u,delta,digest.Sum(nil))
 if delta!=0||active==0||c0<c1{t.Errorf("duo mismatch %s %d %d",kind,delta,active)}
}
"""
probe.write_text(s,encoding='utf-8')
cfg={'Replace':{str(local/'shared_entry_test.go'):str(probe),str(d):str(work/'sync.go'),str(u):str(work/'duo.go')}}
(work/'paired.json').write_text(json.dumps(cfg))
