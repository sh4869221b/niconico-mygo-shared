"""Windows-only disposable worktree. Enforce blob parity for the proposed renderer patch."""
from pathlib import Path
import subprocess, sys, shutil
h=Path(__file__).resolve().parent
root=Path(sys.argv[1])
test='mygo/internal/gpu/d3d11/atlas_windows_test.go'
blobs={
    'mygo/internal/gpu/d3d11/d3d11.go':'1a9bae4a37c250700eae0196aeaf72bcc3f42d65',
    'mygo/internal/scene/atlas.go':'1d0f207197794779a394dca1f08239f869e23858',
    test:'bff53c234285964f7b32322b418d639261a20cdd',
}
assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip()=='b02013fd1fc4cfe59543a6f40a066a9d2a334d51'
for name in blobs:
    path=root/name
    if name!=test:path.write_bytes(path.read_bytes().replace(b'\r\n',b'\n'))
patch=(h/'atlas-preview.patch').read_bytes().replace(b'\r\n',b'\n')
subprocess.run(['git','-c','core.autocrlf=false','apply','--no-index','--unidiff-zero','--whitespace=error','-'],input=patch,cwd=root,check=True)
for name,sha in blobs.items():
    assert subprocess.check_output(['git','hash-object','--no-filters',name],cwd=root,text=True).strip()==sha,name
print('PROBE atlas-source',*blobs.values(),flush=True)
if len(sys.argv)>2:
    orig,local,app=Path(sys.argv[2]),Path(sys.argv[3]),sys.argv[4]
    shutil.copyfile(root/test,orig/test)
    for ref,path,count in [('before',orig,1),('after',root,5)]:
        out=subprocess.run(['go','test','-v',f'-count={count}','-buildvcs=false','-mod=readonly','-run','^TestAtlasReplacementAndRepack$','./mygo/internal/gpu/d3d11'],cwd=path,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,encoding='utf-8',errors='replace')
        print(out.stdout,flush=True)
        if ref=='before':assert out.returncode!=0 and 'old pixels after replacing both atlases' in out.stdout
        else:assert out.returncode==0 and out.stdout.count('--- PASS: TestAtlasReplacementAndRepack')==count
        print('PROBE atlas-regression',app,ref,count,out.returncode,flush=True)
    for ref,path in [('before',orig),('after',root),('control',orig)]:
        mod=root.parent/(ref+'.mod')
        for ext in ['.mod','.sum']:shutil.copyfile(local/('go'+ext),mod.with_suffix(ext))
        subprocess.run(['go','mod','edit','-modfile='+str(mod),'-replace=github.com/sh4869221b/niconico-mygo-shared='+str(path)],cwd=local,check=True)
        flags=['-tags=mygo_danmaku_render,mygo_noinspector','-run','^TestWindowsDanmakuFrames$'] if app=='n' else ['-tags=mygo_danmaku_render','-run','^TestDanmakuD3D11$']
        out=subprocess.run(['go','test','-timeout=10m','-v','-count=1','-vet=off','-mod=readonly','-buildvcs=false','-modfile='+str(mod),*flags,'.'],cwd=local,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,encoding='utf-8',errors='replace')
        if out.returncode:print(out.stdout,flush=True)
        assert out.returncode==0 and '--- SKIP' not in out.stdout
        logs=[line.strip().split(': ',1)[1] for line in out.stdout.splitlines() if 'D3D11 ' in line or 'PARITY ' in line or 'offscreen-ms ' in line]
        for line in logs:print('STEP',app,ref,line,flush=True)
        assert sum('PARITY ' in line or ' through=' in line for line in logs)==(4 if app=='n' else 36)
        assert not subprocess.check_output(['git','status','--porcelain'],cwd=local)
        print('PROBE atlas-smoke',app,ref,len(logs),flush=True)
