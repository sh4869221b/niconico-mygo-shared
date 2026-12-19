from pathlib import Path
import json,sys
o=Path(sys.argv[1])
o.mkdir(parents=True,exist_ok=True)
root=Path.cwd()
mf=root/"mygo/ui/video/mf_windows.go"
for variant in ("base","replay"):
 replace={str(root/"playback/rate_windows_test.go"):str(Path(__file__).resolve().parent/"rate.check")}
 if variant=="replay":
  data=mf.read_text()
  data=data.replace('callSetDouble(e.engine, engineSetPlaybackRate, r)',"e.setCurrentRate(r)")
  data=data.replace("return nil\n}\n\nfunc (e *mfEngine) SetVolume","callSetDouble(e.engine,engineSetDefaultRate,r)\n return nil\n}\n\nfunc (e *mfEngine) SetVolume")
  key="func (e *mfEngine) SetRate(r float64) {"
  data=data.replace(key,'''func (e *mfEngine) setCurrentRate(r float64) uintptr {
 result:=callSetDouble(e.engine,engineSetPlaybackRate,r)
 if runtime.GOARCH=="arm64" && !failed(result) {
  callSetDouble(e.engine,engineSetPlaybackRate,r)
 }
 return result
}

'''+key)
  (o/"mf_windows.go").write_text(data)
  replace[str(mf)]=str(o/"mf_windows.go")
 (o/(variant+".json")).write_text(json.dumps({"Replace":replace}))
