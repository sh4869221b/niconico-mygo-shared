"""Run from a clean work directory with base, n and d source trees, e.g. python lab/tools/cadence/build40.py base."""
import sys, os, subprocess, shutil, urllib.request, hashlib
from pathlib import Path
root=Path.cwd()
here=Path(__file__).resolve().parent
lib=(root/sys.argv[1]).resolve()
def run(args,wd=root):
    subprocess.run(args,cwd=wd,check=True)
os.environ.update(CGO_ENABLED="0",GOWORK="off",GOTOOLCHAIN="local",PYTHONUTF8="1")
sample=root/'sample.json'
if not sample.exists():
    urllib.request.urlretrieve('https://raw.githubusercontent.com/xpadev-net/niconicomments/5d209d63a8ce3766ba23e2ed4eecb2d260d08ccb/docs/sample/commentdata/0.json',sample)
if hashlib.sha256(sample.read_bytes()).hexdigest()!='2aff70fff96d56e93c88a4f9140cc40f7b6e3a33069fde0b5d42b5fc56dd9ab5':raise SystemExit('Changed sample')
for app in ("n","d"):
    src=root/app;out=root/(lib.name+"-"+app)
    run([sys.executable,here/'forty.py',app,src,lib,out])
    for name in ('go.mod','go.sum'):shutil.copyfile(src/name,out/name)
    mod='-modfile='+str(out/'go.mod')
    run(['go','mod','edit',mod,'-replace=github.com/sh4869221b/niconico-mygo-shared='+str(lib)],src)
    run(['go','test','-c','-mod=readonly',mod,'-buildvcs=false','-overlay',out/'overlay.json',*(['-tags=mygo_noinspector'] if app=='n' else []),'-o',out/'probe40.exe','.'],src)
    print(out,hashlib.sha256((out/'probe40.exe').read_bytes()).hexdigest(),flush=True)
