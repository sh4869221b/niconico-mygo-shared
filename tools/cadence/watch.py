"""Instrument a disposable test build. The checked-out snapshot stays intact."""
import json, sys, pathlib
base=pathlib.Path(sys.argv[1]).resolve()
out=pathlib.Path(sys.argv[2]).resolve()
out.mkdir(exist_ok=True,parents=True)
over={}
def put(name,text):
 target=out/pathlib.Path(name).name
 target.write_text(text,encoding='utf-8')
 over[str(base/name)]=str(target)
# Read-only IDXGISwapChain::GetLastPresentCount and GetFrameStatistics.
# The first identifies a successful submission, the second its latest
# observed display refresh. Reject incomplete data in the report.
gpu="mygo/internal/gpu/d3d11/d3d11.go"
src=(base/gpu).read_text(encoding='utf-8')
src=src.replace("drawn, err := r.drawFrame(s)","MotionWarp=r.warp; DrawBegin=time.Now(); drawn,err:=r.drawFrame(s); DrawEnd=time.Now()")
tag="r.held = r.ctx1 != 0 && uint32(hr) != dxgiStatusOccluded"
assert src.count(tag)==1
src=src.replace("hr := presentCall(r.swapChain, sync, flags, params)","""if MotionCalling!=nil{MotionCalling()}
 hr := presentCall(r.swapChain, sync, flags, params)""")
put(gpu,src.replace(tag,tag+'''
 if MotionPresent != nil && uint32(hr)!=dxgiStatusOccluded {
   now:=time.Now()
   var count uint32
   var s struct {
     present, refresh, sync, padding uint32
     qpc, gpu int64
   }
   hc:=call(r.swapChain,17,uintptr(unsafe.Pointer(&count)))
   hs:=call(r.swapChain,16,uintptr(unsafe.Pointer(&s)))
   PSync=uint32(sync);PEst=int64(r.cost.estimate);PPeriod=int64(r.cost.refreshPeriod())
   MotionPresent(now,count,s.present,s.refresh,s.sync,s.qpc,uint32(hc),uint32(hs))
   observeSwap(r.swapChain)
 }
''')+'''
var MotionWarp bool
var DrawBegin,DrawEnd time.Time
var PSync uint32
var PEst,PPeriod int64
var MotionCalling func()
var MotionPresent func(time.Time,uint32,uint32,uint32,uint32,int64,uint32,uint32)
''')
# Record existing non-disjoint timestamps when the renderer retrieves
# them. Keep the original asynchronous reads and use their frame origins.
lag="mygo/internal/gpu/d3d11/latency.go"
src=(base/lag).read_text(encoding="utf-8")
assert src.count("q.main = c.took()")==1
src=src.replace("type frameQuery struct {", "type frameQuery struct {\norigin int64")
src=src.replace("q.main = c.took()", "q.main = c.took();q.origin=DrawBegin.Sub(MotionEpoch).Nanoseconds()")
add="c.add(q.main + time.Duration(float64(t1-t0)/float64(clock.Frequency)*float64(time.Second)))"
assert src.count(add)==1
src=src.replace(add,add+"""
        MotionTimes=append(MotionTimes,[3]int64{q.origin, q.main.Nanoseconds(), int64(float64(t1-t0)/float64(clock.Frequency)*float64(time.Second))})
""")
put(lag,src+"\nvar MotionTimes [][3]int64\n")
host="mygo/ui/window.go"
src=(base/host).read_text(encoding="utf-8")
tag='h.last, h.path = s, ""'
assert src.count(tag)==1
put(host,src.replace(tag,tag+'''
 if MotionBuilt != nil {
   x:=float32(-10000)
   for _,g:=range s.Glyphs {
     if g.Color.R==57 && g.Color.G==193 && g.Color.B==127 {x=g.X;break}
   }
   MotionBuilt(time.Now(),x,len(s.Glyphs))
 }
'''))
put("mygo/ui/motion_windows.go",'''
package ui
import (
  "time"
  "github.com/sh4869221b/niconico-mygo-shared/mygo/internal/gpu/d3d11"
)
func CompletedTimes()[][3]int64{return d3d11.MotionTimes}
func SoftwareRenderer()bool{return d3d11.MotionWarp}
func Timing(t time.Time)(int64,int64){return d3d11.DrawBegin.Sub(t).Nanoseconds(),d3d11.DrawEnd.Sub(t).Nanoseconds()}
func StartReport(t time.Time){if d3d11.MotionEpoch.IsZero(){d3d11.MotionEpoch=t}}
func CaptureMode()(uint32,int64,int64){return d3d11.PSync,d3d11.PEst,d3d11.PPeriod}
func StopReport(){d3d11.StopReport()}
func ReadReport()[][8]int64{return d3d11.ReadReport()}
func MotionCalling(fn func()){d3d11.MotionCalling=fn}
var MotionBuilt func(time.Time,float32,int)
func ObserveMotion(fn func(time.Time,uint32,uint32,uint32,uint32,int64,uint32,uint32)){
 d3d11.MotionPresent=fn
}
func (h *Context) MotionRequest()(time.Duration,float32) {
 c:=h.build()
 if c==nil {return -1,0}
 rt:=c.rt
 rt.wakeMu.Lock()
 at:=rt.wakeAt
 rt.wakeMu.Unlock()
 if at.IsZero(){return -1,rt.host.refreshRate()}
 return at.Sub(c.now),rt.host.refreshRate()
}
''')
video="mygo/ui/video/mf_windows.go"
src=(base/video).read_text(encoding="utf-8")
token="func (e *mfEngine) Frame(now time.Time) (media.Picture, bool, bool) {"
assert src.count(token)==1
assert src.count('state      media.State')==1
src=src.replace('state      media.State','state media.State; resumeCheck bool; resumeTime float64')
src=src.replace('case eventWaiting:','case eventWaiting: e.resumeCheck=false')
src=src.replace('case eventPlaying, eventCanPlay:',"""case 15:
 if MotionMode=="recover" && e.state==media.Buffering && !e.resumeCheck {
    e.resumeCheck=true; e.resumeTime=-1
 }
 e.recordMeasure58WakeEvent(event, false)
 e.mu.Unlock()
 return
 case eventPlaying, eventCanPlay:
 e.resumeCheck=false""")
marker='if e.state == media.Loading {\n\t\te.state = media.Ready\n\t}\n\te.mu.Unlock()'
assert src.count(marker)==1
src=src.replace(marker,"""if e.state == media.Loading {e.state=media.Ready}
 verifyClock:=e.state==media.Buffering && e.resumeCheck && e.seekSince.IsZero()
 e.mu.Unlock()
 if verifyClock {
 seconds:=callGetDouble(e.engine,engineGetCurrentTime)
 e.mu.Lock()
 if e.state==media.Buffering && e.resumeCheck && e.seekSince.IsZero() && seconds>=0 {
 if e.resumeTime>=0 && seconds>e.resumeTime {e.state=media.Ready;e.resumeCheck=false}
 e.resumeTime=seconds
 }
 e.mu.Unlock()
 }""")
src=src.replace('e.seekTo, e.seekSince, e.landed = d, time.Now(), false','e.seekTo, e.seekSince, e.landed = d, time.Now(), false; e.resumeTime=-1')
assert src.count('e.state = media.Buffering')==1 and src.count('if e.state == media.Buffering {')==1
src=src.replace('e.state = media.Buffering','e.state = media.Buffering;MotionWaitNS.Store(time.Now().UnixNano())').replace('if e.state == media.Buffering {','if e.state == media.Buffering { MotionRestartNS.Store(time.Now().UnixNano())')
initial="func (e *mfEngine) event(event uint32, param1 uintptr, param2 uint32) {\n\te.mu.Lock()"
assert src.count(initial)==1
src=src.replace(initial,initial+"""
 if event!=18 {
  motionMarks.Lock()
  if len(motionMarks.values)<256 {motionMarks.values=append(motionMarks.values,[3]int64{time.Now().UnixNano(),int64(event),int64(e.state)})}
  motionMarks.Unlock()
 }
 """)
put(video,src.replace(token,token+"""
 defer func(start time.Time){MotionFrameTime.Add(time.Since(start).Nanoseconds())}(time.Now())
 MotionRate=callGetDouble(e.engine,23)
 MotionDefaultRate=callGetDouble(e.engine,21)
 MotionPaused=call(e.engine,engineIsPaused)!=0
 MotionReady=call(e.engine,engineGetReadyState)
 MotionSeeking=call(e.engine,engineIsSeeking)!=0
 """)+"""
var motionMarks struct{sync.Mutex;values [][3]int64}
func MotionMarks(start time.Time) [][3]int64 {
 motionMarks.Lock()
 defer motionMarks.Unlock()
 out:=append([][3]int64(nil),motionMarks.values...)
 for i:=range out{out[i][0]=(out[i][0]-start.UnixNano())/1000000}
 return out
}
var MotionFrameTime,MotionWaitNS,MotionRestartNS atomic.Int64
var MotionRate,MotionDefaultRate float64
var MotionPaused,MotionSeeking bool
var MotionReady uintptr
var MotionMode string
var MotionStatus uint32
""")
put("mygo/internal/gpu/d3d11/reports_windows.go",pathlib.Path(__file__).with_name("sensor.go.in").read_text())
(out/'overlay.json').write_text(json.dumps({"Replace":over}))
