"""From a clean test root. Arguments: label, n or d, app checkout, shared checkout."""
import sys,os,subprocess,shutil,hashlib
from pathlib import Path
label,app,player,library=sys.argv[1:]
src,lib=Path(player).resolve(),Path(library).resolve()
out=Path.cwd()/(label+'-'+app)
here=Path(__file__).resolve().parent
def run(args,cwd=None):subprocess.run(args,cwd=cwd,check=True)
os.environ.update(CGO_ENABLED="0",GOWORK="off",GOTOOLCHAIN="local",PYTHONUTF8="1",GOOS="windows",GOARCH="amd64")
run([sys.executable,here/'forty.py',app,src,lib,out])
run([sys.executable,here/'monitor44.py',lib,out,src])
for name in ('go.mod','go.sum'):shutil.copyfile(src/name,out/name)
mod='-modfile='+str(out/'go.mod')
run(['go','mod','edit',mod,'-replace=github.com/sh4869221b/niconico-mygo-shared='+str(lib)],src)
run(['go','test','-c','-mod=readonly',mod,'-buildvcs=false','-overlay',out/'overlay.json',*(['-tags=mygo_noinspector'] if app=='n' else []),'-o',out/'probe40.exe','.'],src)
print(label,app,hashlib.sha256((out/'probe40.exe').read_bytes()).hexdigest())
