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
   MotionPresent(now,count,s.present,s.refresh,s.sync,s.qpc,uint32(hc),uint32(hs))
 }
''')+'''
var MotionCalling func()
var MotionPresent func(time.Time,uint32,uint32,uint32,uint32,int64,uint32,uint32)
''')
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
src=src.replace("if e.ex != 0 && uint32(callSetDouble(e.ex, engineExIsRateSupported, r)) == 0 {",'if MotionMode!="noquery" && e.ex != 0 && uint32(callSetDouble(e.ex,engineExIsRateSupported,r))==0 {')
src=src.replace("result := callSetDouble(e.engine, engineSetPlaybackRate, r)","""
 result := callSetDouble(e.engine, engineSetPlaybackRate, r)
 if !failed(result) && MotionMode=="candidate" {
   if runtime.GOARCH=="arm64" { callSetDouble(e.engine,engineSetPlaybackRate,r) }
   MotionStatus=uint32(callSetDouble(e.engine,engineSetDefaultRate,r))
 }
 if !failed(result) && MotionMode=="aftercheck" && e.ex!=0 {
    _=callSetDouble(e.ex,engineExIsRateSupported,r)
 }
 if !failed(result) && (MotionMode=="current"||MotionMode=="three") {
    MotionStatus=uint32(callSetDouble(e.engine,engineSetPlaybackRate,r))
    if MotionMode=="three"{MotionStatus=uint32(callSetDouble(e.engine,engineSetPlaybackRate,r))}
 }
 """)
put(video,src.replace(token,token+"""
 MotionRate=callGetDouble(e.engine,23)
 MotionDefaultRate=callGetDouble(e.engine,21)
 MotionPaused=call(e.engine,engineIsPaused)!=0
 MotionReady=call(e.engine,engineGetReadyState)
 MotionSeeking=call(e.engine,engineIsSeeking)!=0
 """)+"""
var MotionRate,MotionDefaultRate float64
var MotionPaused,MotionSeeking bool
var MotionReady uintptr
var MotionMode string
var MotionStatus uint32
""")
(out/'overlay.json').write_text(json.dumps({"Replace":over}))
