"""Build-only instrumentation for user-visible video views, including repaintFrame."""
from pathlib import Path
import sys,subprocess,json

app,source,library,output=sys.argv[1:]
root=Path(library).resolve()
out=Path(output).resolve()
subprocess.run([sys.executable,Path(__file__).with_name("player.py"),*sys.argv[1:]],check=True)
mapping=json.loads((out/"overlay.json").read_text())
def patch(path,changes):
    dest=out/Path(path).name
    key=str(root/path)
    s=Path(mapping["Replace"].get(key,root/path)).read_text(encoding="utf-8")
    for before,after in changes:
        assert s.count(before)==1,(path,before)
        s=s.replace(before,after)
    dest.write_text(s,encoding="utf-8")
    mapping["Replace"][key]=str(dest)

patch("mygo/ui/video/mf_windows.go",[
    ("hr := call(e.engine, engineTransferVideoFrame", "MotionAttempts++; hr := call(e.engine, engineTransferVideoFrame"),
    ("MotionVideoPTS=100*pts", "MotionTransfers++; MotionVideoPTS=100*pts"),
    ("var MotionVideoPTS int64","var MotionVideoPTS,MotionAttempts,MotionTransfers int64")])
patch("mygo/ui/engine_video.go", [
    ("if pic, changed, ok := v.e.Frame(c.now); ok {","MotionPulls++; if pic, changed, ok := v.e.Frame(c.now); ok {"),
    ("c.After(time.Duration(float64(d) / p.rate))","MotionAsks++; c.After(time.Duration(float64(d) / p.rate))")])
patch("mygo/ui/motion_windows.go",[("var DisplayDelay time.Duration","var MotionAsks, MotionPulls, MotionLayer int64\nvar DisplayDelay time.Duration")])
candidate=(root/"danmaku/video.go").exists()
if candidate:
    patch("danmaku/video.go", [
        ("p.AnimationFrame()", "ui.MotionLayer++; p.AnimationFrame()"),
        ("p.After(v.due.Sub(now))","ui.MotionLayer++; p.After(v.due.Sub(now))"),
        ("p.After(time.Duration(max(","ui.MotionLayer++; p.After(time.Duration(max(")])
(out/"overlay.json").write_text(json.dumps(mapping))
path=out/"player_test.go"
s=path.read_text(encoding="utf-8")
if candidate:
    setup="pp.danmakuFPS=limit" if app=="n" else "a.nativeDisplay.DanmakuFPS=limit"
    s=s.replace("stream.SetVolume(0)",'limit,_:=strconv.Atoi(os.Getenv("DANMAKU_LIMIT")); '+setup+'; stream.SetVolume(0)')
s=s.replace("type point struct {","type point struct {\nPulls,Asks,Attempts,Transfers,Layer,CPU,Memory int64; Repaint bool")
s=s.replace("func TestMain(",'''
var ps = syscall.NewLazyDLL("kernel32.dll")
var times = ps.NewProc("GetProcessTimes")
var memory = ps.NewProc("K32GetProcessMemoryInfo")
func resources()(int64,int64){
 var stamps [4]int64
 var mem struct{Size,Fault uint32;Peak,Working uintptr; Rest [6]uintptr}
 mem.Size=uint32(unsafe.Sizeof(mem))
 proc:=^uintptr(0)
 r,_,_:=times.Call(proc,uintptr(unsafe.Pointer(&stamps[0])),uintptr(unsafe.Pointer(&stamps[1])),uintptr(unsafe.Pointer(&stamps[2])),uintptr(unsafe.Pointer(&stamps[3])))
 v,_,_:=memory.Call(proc,uintptr(unsafe.Pointer(&mem)),uintptr(mem.Size))
 if r==0 || v==0{return -1,-1}
 return (stamps[2]+stamps[3])*100,int64(mem.Working)
}
func TestMain(''')
# Record the layer immediately before each submission instead of assuming
# every present has a corresponding view build. Count repeated clocks too.
i=s.index("last.Count = len(overlay.Active)")
j=s.index('if mode=="seek"',i)
body=s[i:j]
s=s[:i]+s[j:]
s=s.replace("last.Built = t.Sub(epoch).Nanoseconds()",'''
    if last.Built!=0 {
        records=append(records,point{Repaint:true,Start:t.Sub(epoch).Nanoseconds(),Stage:stage,Hz:last.Hz,Rate:stream.Rate(),Width:overlay.Width,Media:int64(stream.Position()),Buffer:stream.Buffering(),PTS:video.MotionVideoPTS,X:-10000})
        last=&records[len(records)-1]
    }
    last.Built=t.Sub(epoch).Nanoseconds()
    last.CPU,last.Memory=resources()
    last.Pulls,last.Asks,last.Layer=ui.MotionPulls,ui.MotionAsks,ui.MotionLayer
    last.Transfers,last.Attempts=video.MotionTransfers,video.MotionAttempts
    last.OverlayMS=overlay.Last
    '''+body)
s=s.replace('}else if p>=4500*time.Millisecond{stop()}', '''}else if mode=="stream" {if p>=8600*time.Millisecond{stop()}}else if p>=4500*time.Millisecond{stop()}''')
s=s.replace('time.AfterFunc(10*time.Second','time.AfterFunc(24*time.Second')
assert 'mode=="stream"' in s and 'last.Transfers' in s
s=s.replace('stream, e := video.Open(os.Args[1])', '''openClip:=video.Open
        if mode=="stream" {openClip=video.OpenURL}
        stream, e := openClip(os.Args[1])''')
assert "openClip=video.OpenURL" in s
path.write_text(s,encoding="utf-8")
