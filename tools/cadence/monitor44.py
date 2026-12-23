"""Build-time overlays. Never run these probes outside an isolated test process."""
import json,sys
from pathlib import Path
root,out=map(lambda s:Path(s).resolve(),sys.argv[1:3])
here=Path(__file__).resolve().parent
mapping=json.loads((out/'overlay.json').read_text())
def patch(name,edits,extra=''):
    key=str(root/name)
    s=Path(mapping['Replace'].get(key,key)).read_text(encoding='utf8')
    for old,new in edits:
        assert s.count(old)==1,(name,old,s.count(old))
        s=s.replace(old,new)
    dest=out/Path(name).name
    dest.write_text(s+extra,encoding='utf8')
    mapping['Replace'][key]=str(dest)

patch('mygo/internal/scene/scene.go',[('type Glyph struct {','type Glyph struct {\nProbe [4]float32'),('type Scene struct {','type Scene struct {\nProbeMS float32')])
patch('mygo/ui/text_label.go',[('dst.Transform = scene.Affine{}','dst.Probe=[4]float32{};dst.Transform = scene.Affine{}')],(here/'command.go.in').read_text())
line='labels.Draw(&d.Layouts[i], box, item.Body, font, color, border, item.Style.Position != Scroll)'
patch('danmaku/overlay.go',[(line,'''if ProbeMode==0 {'''+line+'''} else {labels.ProbeDraw(ProbeMode,item.Row,&d.Layouts[i],box,item.Body,font,color,border,item.Style.Position!=Scroll,item.Start,item.End,d.Last,item.Width,r.W,r.X)}''')], '\nvar ProbeMode int\n')
patch('mygo/internal/gpu/gpu.go',[('in.Color = straight(g.Color)','in.Border=g.Probe;in.Color = straight(g.Color)')])
patch('mygo/internal/gpu/d3d11/d3d11.go',[('import (','import (\n"slices"\n"math"'),('type Renderer struct {','type Renderer struct {\n probePrevious []gpu.Instance'),
 ('// Upload the instances, growing the buffer as needed.','''// Upload only if the anchor-relative instance stream changed.
 reuse:=false
 if os.Getenv("MYGO_PROBE")=="gpu" {
  for i:=range b.Instances{
   m:=&b.Instances[i]
   if m.Border[3]==-1 && (m.Params[0]==2 || m.Params[0]==3 || m.Params[0]==5) {
    x:=m.Border[0]-m.Border[1]*(s.ProbeMS-m.Border[2])
    m.Rect[0]-=float32(math.Round(float64(x)))
    ProbeAnchors++
   }
  }
  if r.instBuf!=0 && slices.Equal(r.probePrevious,b.Instances){reuse=true;ProbeReuse++} else {r.probePrevious=append(r.probePrevious[:0],b.Instances...)}
 }
 if !reuse {'''),
 ('copy(dst, b.Instances)','copy(dst, b.Instances);ProbeBytes+=int64(n*gpu.InstanceSize)'),
 ('globals := [4]float32{float32(s.Width), float32(s.Height), 0, 0}', '''}
 globals := [4]float32{float32(s.Width), float32(s.Height), s.ProbeMS, 0}''')], '\nvar ProbeBytes,ProbeReuse,ProbeAnchors int64\n')
patch('mygo/internal/gpu/d3d11/shader.go',[('import (','import (\n"os"')],'''
func init(){
 if os.Getenv("MYGO_PROBE")!="gpu" && os.Getenv("MYGO_PROBE")!="jit"{return}
 move:=`
 if (i.border.w == -1 && (i.params.x == 2 || i.params.x == 3 || i.params.x == 5)) {
    precise float x = i.border.x - i.border.y * (pad.x - i.border.z);
    i.rect.x += sign(x) * floor(abs(x) + 0.5);
 }
 `
 vs:="VSOut vs(uint vid : SV_VertexID, Inst i) {"
 class:="ClassOut classvs(uint vid : SV_VertexID, Inst i) {"
 shaderSource=strings.Replace(shaderSource,vs,vs+move,1)
 classSource=strings.Replace(classSource,class,class+move,1)
}
''')
patch('mygo/ui/motion_windows.go',[],'''
func ProbeSummary()[6]int64{return [6]int64{ProbeFixed,ProbeBad,ProbeMoving,d3d11.ProbeBytes,d3d11.ProbeReuse,d3d11.ProbeAnchors}}
''')
p=out/'player_test.go'
s=p.read_text(encoding='utf8').replace('messages:=workload(os.Args[3]);','''dm.ProbeMode=map[string]int{"fixed":1,"check":2,"gpu":3}[os.Getenv("MYGO_PROBE")];messages:=workload(os.Args[3]);''')
s=s.replace('type point struct {','type point struct {\n Probe [6]int64;').replace('last.MF=video.ReportFrames;', 'last.Probe=ui.ProbeSummary();last.MF=video.ReportFrames;')
s=s.replace('case "real","off":','''case "mix44","scroll44","burst44","fixed44","low44":
  for i:=0;i<2500;i++{
    at:=int64(i*4+1000)
    var cmd []string
    if kind=="low44"{at=int64(i*80+1000)}
    if kind=="mix44" && i%10<2 {cmd=[]string{[]string{"ue","shita"}[i%2]}}
    if kind=="burst44" {at=1000+int64(i/500)*5000}
    if kind=="fixed44" {if i>=500{break};at=900;if i%6<5{cmd=[]string{"ue"}}}
    add(fmt.Sprintf("弾幕 %04d",i),at,cmd...)
  }
 case "real","off":''')
player=Path(sys.argv[3]).resolve()
opening=player/"native_danmaku_start.go"
if opening.exists() and "pp.cues=cues" in s:
    code=opening.read_text(encoding='utf8')
    assert 'd.opening = w' in code and 'w.batch = &danmaku.StartMetrics' in code
    code=code.replace('d.opening = w','probeTried++;d.opening = w').replace('w.batch = &danmaku.StartMetrics','probeAdopted+=n;w.batch = &danmaku.StartMetrics')
    if out.name == 'early-n':
        # Local read as in the candidate, no separate shaper.
        entry='func (d *danmakuOverlay) prepareOpening(r ui.Rect, scale float32) {'
        assert entry in code
        code=code.replace(entry,entry+'\n return')
    if out.name == 'trace-n':
        code=code.replace('probeTried++;', 'probeTried++;println("try",time.Now().UnixMilli(),v.width,v.height,v.scale,v.font);')
        code=code.replace('if extent == nil {','println("factory",time.Now().UnixMilli(),extent!=nil);if extent == nil {')
        code=code.replace('w.measure(cues, extent, deadline)','w.measure(cues, extent, deadline);println("done",time.Now().UnixMilli(),len(w.ready),w.canceled.Load())')
        code=code.replace('if w.view != v ||','println("take",time.Now().UnixMilli(),v.width,v.height,v.scale,v.font,len(w.ready),d.Last);if w.view != v ||')
        code=code.replace('d.opening = nil','println("drop",time.Now().UnixMilli(),len(w.ready));d.opening = nil')
    dest=out/opening.name
    dest.write_text(code,encoding="utf8")
    mapping["Replace"][str(opening)]=str(dest)
s=s.replace('type point struct {','var probeTried,probeAdopted int\ntype point struct {\nTried,Adopted int;')
s=s.replace('last.MF=video.ReportFrames;','last.Tried,last.Adopted=probeTried,probeAdopted;last.MF=video.ReportFrames;')
if out.name in ('side-n','orig-n','prev-n','early-n'):
    # Supply a real, temporary MP4 + yt-dlp style sibling. Keep the
    # existing video.Open call and hand that stream into application.open.
    import shutil
    for kind,count in [('256',256),('4200',4200),('mix44',2500),('low44',2500)]:
        rows=[]
        for i in range(count):
            cmd=[]
            step=0
            if kind=='mix44':step=4
            if kind=='low44':step=80
            if kind!='low44' and i%(10 if step else 9)<2:cmd=[['ue','shita'][i%2]]
            rows.append(dict(body=f'弾幕 {i:04d}', vposMs=1000+i*step, commands=cmd))
        shutil.copyfile(here/'60hd.mp4',out/(kind+'.mp4'))
        (out/(kind+'.comments.json')).write_text(json.dumps(rows),encoding='utf8')
    old='pp:=a.replace(stream,"temporary.mp4",false)\n pp.cues=cues'
    assert old in s
    s=s.replace(old,'''a.files=commentFileSource{openCommentFile,newPosterKey()}
 a.openVideo=func(path string)(*ui.VideoPlayer,error){return stream,nil}
 a.post=func(update func()){mygo.RunOnMain(func(){a.win.Update(update)})}
 a.settings.values.Offline=true
 a.volume=0
 a.open(os.Args[1],routeStartup)
 pp:=a.current
 if pp==nil {panic("local open failed")}''')
    s=s.replace('messages:=workload(os.Args[3]); cues:=makeDanmakuCues(messages)','')
    s=s.replace('mygo.NewWindow(mygo.WindowOptions{Title:', 'a.win=mygo.NewWindow(mygo.WindowOptions{Title:')
if out.name in ('trace-n', 'app-n', 'ref-n','side-n','orig-n','prev-n','early-n'):
    # Real header, video, status, and playback controls. Do not call
    # application.start or read user settings and login on the test PC.
    old='draw:=func(c *ui.Context){ui.Column(c).Fill().Children(func(){pp.drawVideo(c)})}'
    assert old in s
    s=s.replace(old,'a.settings.values.Offline=true; a.volume=0; draw:=a.draw')
    # Keep the player width fixed. For the taller trial the 16:9
    # picture fits with and without the transport controls.
    assert 'Width:width,Height:width*9/16,' in s
    s=s.replace('Width:width,Height:width*9/16,','Width:width,Height:map[bool]int{false:width*9/16,true:720}[os.Getenv("OPEN_TALL")=="1"],')
p.write_text(s,encoding='utf8')
(out/'overlay.json').write_text(json.dumps(mapping))
