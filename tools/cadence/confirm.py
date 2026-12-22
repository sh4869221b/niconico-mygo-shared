"""Verify the pinned public consumer tags, then build their instrumented playback views."""
import sys, os, subprocess, urllib.request, hashlib
from pathlib import Path
import json
root=Path.cwd()
here=Path(__file__).resolve().parent
def run(args,wd=root):
    subprocess.run(args,cwd=wd,check=True)
os.environ.update(CGO_ENABLED="0",GOWORK="off",GOTOOLCHAIN="local",PYTHONUTF8="1")
sample=root/'sample.json'
if not sample.exists():
    urllib.request.urlretrieve('https://raw.githubusercontent.com/xpadev-net/niconicomments/5d209d63a8ce3766ba23e2ed4eecb2d260d08ccb/docs/sample/commentdata/0.json',sample)
if hashlib.sha256(sample.read_bytes()).hexdigest()!='2aff70fff96d56e93c88a4f9140cc40f7b6e3a33069fde0b5d42b5fc56dd9ab5':raise SystemExit('Changed sample')
for app in ("n","d"):
    src=root/app;out=root/("final-"+app)
    run(["go","mod","download"],src)
    run(["go","mod","verify"],src)
    info=json.loads(subprocess.check_output(['go','list','-mod=readonly','-m','-json','github.com/sh4869221b/niconico-mygo-shared'],cwd=src))
    assert info["Version"]=="v0.3.1" and info["Sum"]=="h1:KFBzLytinCLjqpwpIz5JaXWgRZnKaN5SHt/Qr1rS2wc=" and "Replace" not in info
    print(app,info["Version"],info["Sum"],flush=True)
    run(["go","mod","vendor"],src)
    run(["git","diff","--exit-code","--","go.mod","go.sum"],src)
    lib=src/'vendor/github.com/sh4869221b/niconico-mygo-shared'
    for p in ("mygo/ui/burst_windows.go","mygo/internal/text/burst_windows.go","mygo/internal/text/dwrite_windows.go","danmaku/overlay.go","danmaku/burst_windows.go"):
        assert (lib/p).read_bytes()==(Path(info["Dir"])/p).read_bytes(),p
    run([sys.executable,here/'forty.py',app,src,lib,out])
    run(['go','test','-c','-mod=vendor','-buildvcs=false','-overlay',out/'overlay.json',*(['-tags=mygo_noinspector'] if app=='n' else []),'-o',out/'probe40.exe','.'],src)
    print(app,hashlib.sha256((out/'probe40.exe').read_bytes()).hexdigest(),flush=True)
