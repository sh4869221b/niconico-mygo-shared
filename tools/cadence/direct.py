"""Compile the pinned trees separately. Time only the app-independent overlay's recorder."""
from pathlib import Path
import sys,json,itertools,os,subprocess
h=Path(__file__).resolve().parent
root=Path(sys.argv[1]).resolve()
p=Path(sys.argv[2]).resolve()
p.mkdir(parents=True,exist_ok=True)
programs=[]
for i,sha in enumerate(sys.argv[3:]):
 work=p/f'version-{i}'
 subprocess.run(['git','worktree','add','--detach',str(work),sha],cwd=root,check=True)
 assert subprocess.check_output(['git','rev-parse','HEAD'],cwd=work,text=True).strip()==sha
 cfg=p/f'map-{i}.json'
 cfg.write_text(json.dumps({'Replace':{str(work/'danmaku/direct_test.go'):str(h/'direct.go.in')}}))
 exe=p/f'direct-{i}.exe'
 subprocess.run(['go','test','-c','-buildvcs=false','-mod=readonly','-overlay',str(cfg),'-o',str(exe),'./danmaku'],cwd=work,check=True)
 assert not subprocess.check_output(['git','status','--porcelain'],cwd=work)
 programs.append((sha,exe))
assert len(programs)==3
reference={}
cases=os.environ["CASES"].split(",")
orders=list(itertools.permutations(programs))
for i in range(18):
 for rank,(sha,exe) in enumerate(orders[i%6]):
  proc=subprocess.run([exe,'-test.v','-test.run=^TestDirectLabelTimes$'],cwd=p,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,encoding='utf-8',errors='replace')
  if proc.returncode:print(proc.stdout[-1200:]);sys.exit(1)
  samples=[l for l in proc.stdout.splitlines() if l.startswith('STEP ')]
  assert len(samples)==len(cases)
  for case,line in zip(cases,samples):
   name,key,values=line.split(" ",3)[1:]
   assert name==case
   times,counts=[[int(x)for x in group.split()]for group in values[1:-1].split('] [')]
   assert len(times)==len(counts)==60 and min(times)>0
   if case not in reference:reference[case]=[key,counts]
   assert reference[case]==[key,counts],(i,rank,sha,case)
   print('STEP',sha,i,rank,name,key,','.join(str(n)for n in times),','.join(str(n)for n in counts))
  sys.stdout.flush()
