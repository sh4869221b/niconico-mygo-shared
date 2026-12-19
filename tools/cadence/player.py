"""Run the release players' own code in disposable, pinned worktrees."""
import json, pathlib, subprocess, sys, os
from pathlib import Path
here=Path(__file__).resolve().parent
app,copy,shared,temp=sys.argv[1:5]
work=Path(temp).resolve()
copy=Path(copy).resolve()
shared=Path(shared).resolve()
work.mkdir(parents=True,exist_ok=True)
subprocess.run([sys.executable,str(here/"watch.py"),str(shared),str(work)],check=True)
mf=work/"mf_windows.go"
src=mf.read_text(encoding="utf-8").replace("e.pausedSeek.transferred(pts)","MotionVideoPTS=100*pts; e.pausedSeek.transferred(pts)")+"\nvar MotionVideoPTS int64\n"
mf.write_text(src,encoding="utf-8")
s=(here/"main_windows.go").read_text(encoding="utf-8")
s=s.replace('"github.com/sh4869221b/niconico-mygo-shared/danmaku"','"testing"\n "sort"')
# Spaced scrolling rows over low density and ordinary mixed waves.
s=s.replace('case "W":', 'case "S":step,burst=200,1500; case "A":step,burst=200,320; case "B":step,burst=10,250;case "W":')
s=s.replace('list = append(list, row{body, at, commands})','''if (mode=="S" || mode=="A" || mode=="B") && i >= 8000/step {
        commands=nil
        body=fmt.Sprintf("左%d",i%5)+strings.Repeat("　",78)+"右"
    }
    list = append(list, row{body, at, commands})''')
assert 'mode=="S"' in s
# T starts the same 256/250/39 mixed wave as BenchmarkMixedBurst,
# with the two ordinary coloured tracking labels from the movie fixture.
s=s.replace('list := []row{{"ABC", 1000, []string{"#39c17f"}}, {"ABC", 5000, []string{"#39c17f"}}}', '''list := []row{{"ABC", 1000, []string{"#39c17f"}}, {"ABC", 5000, []string{"#39c17f"}}}
if mode=="T" {
 for i:=0;i<256+250+39;i++ {
  at:=int64(1200)
  if i>=256{at=3100}
  var commands []string
  if i>=256+250{commands=[]string{[]string{"ue","shita"}[i%2]}}
  list=append(list,row{fmt.Sprintf("弾幕 %05d A",i),at,commands})
 }
}''')
s=s.replace('case "M":','case "T":step,burst=8001,0; case "M":')
assert 'i<256+250+39' in s and 'step,burst=8001' in s
s=s.replace('func main() {','func TestMain(_ *testing.M) {')
s=s.replace('func rows(mode string) []danmaku.Cue {','func rows(mode string) []timedComment {')
s=s[:s.index('return danmaku.Cues(list')] + ''' result:=make([]timedComment,0,len(list))
for _,r:=range list{result=append(result,timedComment{Body:r.Body,VposMs:r.At,Commands:r.Cmd})}
sort.SliceStable(result,func(i,j int)bool{return result[i].VposMs<result[j].VposMs})
return result
}

''' + s[s.index('type point struct'):];s=s.replace('type point struct {','type point struct {\n Stage int\n OverlayMS int64')
s=s.replace('cues := rows(os.Args[3])','messages:=rows(os.Args[3]); cues:=makeDanmakuCues(messages)')
if app=='n':
 setup='''a:=newApplication()
 pp:=a.replace(stream,"temporary.mp4",false)
 pp.cues=cues
 overlay:= &pp.danmaku
 draw:=func(c *ui.Context){ui.Column(c).Fill().Children(func(){pp.drawVideo(c)})}
 change:=func(value float64){if !pp.setRate(value){fail=fmt.Errorf("rejected: %s",pp.rateNotice);stop()}}
 toggle:=pp.toggle
 seek:=pp.seek'''
else:
 setup='''stream.PrepareStart(0)
 n:=&nativePlayer{stream:stream,recorded:true,showComments:true,stagedComments:&nativeCommentData{rows:messages,cues:cues}}
 p:=&playerWindow{native:n}
 a:=&browser{player:p}
 overlay:= &n.danmaku
 draw:=func(c *ui.Context){a.drawPlayer(p,c)}
 change:=func(value float64){n.setPlaybackRate(value);if n.playbackRateNotice!=""{fail=fmt.Errorf("rejected: %s",n.playbackRateNotice);stop()}}
 toggle:=n.togglePlayback
 seek:=func(at time.Duration){n.seek(at,"keyboard")}'''
s=s[:s.index('		stream.SetVolume(0)')]+setup+'''
 stream.SetVolume(0)
 stage:=0
 var changed time.Time
 advance:=func(){stage++;changed=time.Now()}
 '''+s[s.index('		ui.MotionBuilt ='):]
s=s.replace('view := ui.Video(c, stream).Fill().Fit(ui.Contain).Background(ui.RGB(0, 0, 0))','draw(c)')
s=s[:s.index('			if !initialized')]+'''            if !initialized && !stream.Preparing() && stream.Position()>=750*time.Millisecond {
               change(rate)
               initialized=true
               advance()
            }
 '''+s[s.index('			r := ui.Rect{}'):]
s=s.replace('PTS: lastPTS','PTS:video.MotionVideoPTS,Stage:stage,OverlayMS:overlay.Last,MediaWork:video.MotionFrameTime.Swap(0)').replace('overlay.Draw(c, r, cues, ms, nil)','').replace('a.Box.X(ms, r.W)','a.Box.X(overlay.Last,overlay.Width)').replace('ms := p.Milliseconds()','').replace('Width: r.W,','Width: overlay.Width,')
s=s[:s.index('			rev, now :=')] + '''            if mode=="seek" {
               switch stage{
               case 1:if p>=1800*time.Millisecond{toggle();advance();c.After(40*time.Millisecond)}
               case 2:if time.Since(changed)>350*time.Millisecond{seek(3*time.Second);advance()};c.After(40*time.Millisecond)
               case 3:if time.Since(changed)>600*time.Millisecond{toggle();advance()};c.After(40*time.Millisecond)
               case 4:if p>=4200*time.Millisecond{change(1);advance()}
               case 5:if p>=5500*time.Millisecond{stop()}
               }
            }else if p>=4500*time.Millisecond{stop()}
			if len(records)>1800{stop()}
''' + s[s.index('		})})'):]
s=s.replace('video.SetMeasure58Trace(nil)','').replace('time.AfterFunc(8*time.Second','time.AfterFunc(10*time.Second')
s=s.replace("p := stream.Position()", "p := stream.Position(); if p>=500*time.Millisecond {ui.StartReport(epoch)}").replace("quit = true","quit = true;ui.StopReport()").replace(".Encode(records)",'.Encode(map[string]any{"frames":records,"stats":ui.ReadReport(),"times":ui.CompletedTimes()})')
s=s.replace("Stage int","Stage int; Interval uint32; Estimate,Period int64").replace("last.Last, last.Shown","last.Interval,last.Estimate,last.Period=ui.CaptureMode();last.Last, last.Shown")
s=s.replace("Stage int;", "Stage int; DrawBegin,DrawEnd int64; Software bool; MediaWork int64;").replace("last.Interval,last.Estimate,last.Period=ui.CaptureMode()","last.Interval,last.Estimate,last.Period=ui.CaptureMode();last.Software=ui.SoftwareRenderer(); last.DrawBegin,last.DrawEnd=ui.Timing(epoch)")
s=s.replace("Stage int;", "Stage int; DisplayDelay,NowLag int64;").replace("Stage:stage,", "Stage:stage,DisplayDelay:int64(ui.DisplayDelay),NowLag:start-c.Now().Sub(epoch).Nanoseconds(),")
assert "DisplayDelay:int64(ui.DisplayDelay)" in s
s=s.replace("Stage int;", "Stage int; GlyphCapacity int;").replace("last.Glyphs = n","last.Glyphs = n; last.GlyphCapacity = ui.GlyphCapacity")
assert "last.GlyphCapacity = " in s
dest=work/'player_test.go'
dest.write_text(s,encoding='utf-8')
overlay=work/'overlay.json'
repl=json.loads(overlay.read_text(encoding="utf-8"))
repl['Replace'][str(copy/'shared_player_test.go')]=str(dest)
overlay.write_text(json.dumps(repl))

# Also stage a frame-by-frame comparison without the timing instrumentation.
pure=(here/"entry.go.in").read_text(encoding="utf-8")
pure=pure.replace("// INPUT",s[s.index("type row struct"):s.index("type point struct")])
view=setup[:setup.index("change:=")]
if app=="n":
    view+='if !pp.setRate(float64(rate)){t.Fatal(pp.rateNotice)}'
else:
    view+='n.setPlaybackRate(float64(rate)); if n.playbackRateNotice!="" {t.Fatal(n.playbackRateNotice)}'
pure=pure.replace("// SETUP",view)
probe=work/'entry_test.go'
probe.write_text(pure,encoding='utf-8')
(work/'entry-overlay.json').write_text(json.dumps({"Replace":{str(copy/'shared_entry_test.go'):str(probe)}}))
