"""Negative/positive controls, native Git detail comparison and disposable package lifecycle for the RC benchmark."""
from pathlib import Path as P
import os,sys,subprocess as sp,shutil,json,re,time,tiktoken,zipfile,hashlib,importlib.util
spec=importlib.util.spec_from_file_location('terminal_evidence',P(__file__).with_name('terminal-evidence.py'))
b=importlib.util.module_from_spec(spec);spec.loader.exec_module(b)
root=P(sys.argv[1]).resolve();out=P(sys.argv[2]).resolve();out.mkdir(exist_ok=True,parents=True)
prof=root/'candidate2';exe=prof/'skills/rtk-output/rtk-codex.exe'
def scope():
    case=root/'controls';case.mkdir(exist_ok=True)
    b.save(case/'package.json',{'private':True,'scripts':{'test':'node data.cjs'}})
    (case/'data.cjs').write_text("const fs=require('node:fs');fs.writeSync(1,fs.readFileSync('payload'));fs.writeSync(2,fs.readFileSync('stderr'));process.exitCode=Number(process.env.RC || 0);",encoding='utf8')
    resource=b'order,value\n'+b''.join(('r-%04d,ok\n'%i).encode() for i in range(1800))
    control={}
    for label,data,err,code,envchg,transform in [
     ('separate-success',resource,'warning: étoile stderr\n'.encode(),0,{},'view'),
     ('separate-failure',resource,'src/example.ts:341:17 expected 12, got 24 🧰\n'.encode(),7,{},'error'),
     ('binary',b'\x00\xff\x80\n'+resource,b'\xaf\x00\n',0,{},'raw'),
     ('malformed-json',b'{"data":invalid}'*1200,b'',0,{},'raw'),
     ('small',b'id,value\nrow,ok\n',b'',0,{},'raw'),
     ('secret',b'API_KEY=FAKE_LOCAL_ONLY\n'+resource,b'',0,{},'raw'),
     ('recall-disabled',resource,b'',0,{'CODEX_RTK_RECALL_DISABLE':'1'},'raw'),
     ('store-denied',resource,b'',0,{'CODEX_RTK_STATE_DIR':str(case/'data.cjs')},'raw'),
     ('above-limit',b'id,x\n'*1_680_000,b'',0,{},'raw')]:
     (case/'payload').write_bytes(data);(case/'stderr').write_bytes(err)
     e=b.env_for(root,label,'test');e.update(RC=str(code),**envchg)
     cmd='npm test';raw=b.ps(cmd+'; exit $LASTEXITCODE',case,e)
     assert raw.returncode==code and err in raw.stderr,(label,raw.returncode,raw.stderr[:128])
     modes={}
     for mode,line in [('default',cmd),('explicit',cmd+' # rtk-evidence')]:
      h=b.actual_hook(prof,line,case,e);assert h
      p=b.ps(h,case,e);assert p.returncode==code and p.stderr==raw.stderr,(label,mode,p.returncode,p.stderr[:400],raw.stderr[:400])
      hint=re.search(rb'recall ([a-f0-9]{32}) --full',p.stdout)
      if mode=='default' or transform=='raw': assert p.stdout==raw.stdout and not hint,(label,mode,len(p.stdout),len(raw.stdout))
      else:
       assert hint,(label,p.stdout[:500])
       hbytes=sp.run([exe,'recall',hint[1].decode(),'--full'],capture_output=True,env=e);assert not hbytes.returncode and hbytes.stdout==raw.stdout and not hbytes.stderr
       if transform=='error':assert data in p.stdout and b'did not report success' in p.stdout
      modes[mode]=dict(stdout_exact=p.stdout==raw.stdout,stderr_exact=p.stderr==raw.stderr,status=p.returncode,handle=bool(hint),full_original_exact=bool(hint) or p.stdout==raw.stdout)
     control[label]=modes
     if transform=='raw':
      items=sp.run([exe,'recall','--list'],capture_output=True,env=e)
      assert not re.search(rb'\b[a-f0-9]{32}  ',items.stdout),label
    (case/'payload').write_bytes(resource);(case/'stderr').write_bytes(b'')
    e=b.env_for(root,'grammar','test'); raw=b.ps('npm test; exit $LASTEXITCODE',case,e); assert not raw.returncode
    for c in ['npm test > saved.csv','npm test # raw','npm test #raw','npm test | ConvertTo-Json','npm test | Tee-Object -FilePath sink.csv # rtk-evidence','npm test && npm run build # rtk-evidence','git log # rtk-evidence','python -m pytest --junitxml=result.xml','Get-ChildItem # rtk-evidence']:
     assert not b.actual_hook(prof,c,case,e),c
    c='npm test > saved.csv';r=b.ps(c,case,e);native=(case/'saved.csv').read_bytes();r=b.ps(b.actual_hook(prof,c,case,e) or c,case,e);assert not r.returncode and (case/'saved.csv').read_bytes()==native and resource.replace(b'\n',b'') in native.replace(b'\r',b'').replace(b'\n',b'')
    r=b.ps('npm test # raw',case,e);assert r.stdout==raw.stdout and not r.stderr
    # Native Tee consumes PowerShell text records and normalizes newlines. Compare *its* output to its own native control.
    c='npm test 2>&1 | Tee-Object -FilePath sink.csv';native=b.ps(c,case,e);native_bytes=(case/'sink.csv').read_bytes()
    h=b.actual_hook(prof,c,case,e);assert h
    r=b.ps(h,case,e);assert not r.returncode and r.stdout==native.stdout and (case/'sink.csv').read_bytes()==native_bytes and b'full output:' not in native_bytes
    control['machine_consumers']={'excluded_grammar_cases':9,'actual_redirect_exact':True,'actual_raw_exact':True,'tee_before_filter_exact':True,'tee_terminal_view_equal_to_raw':True}
    b.save(out/'scope-controls.json',control)

if '--git-only' not in sys.argv:scope()
# No new Git presentation code. Compare complete Git, requested overview alone, and a real detail request on this exact pinned history.
repo=P(__file__).resolve().parents[2]
e=b.env_for(root,'git','test')
rows=[]
for project,base in [(repo,'fea3b09'),(repo.parent/'TheBean',None)]:
 if base is None:base=b.ps('git rev-parse HEAD',project,e).stdout.decode().strip()
 seen=set()
 for n in (10,20,50):
  allcmd=f'git log --format=fuller -{n} {base}'; over=f"git log --format='%H %s' -{n} {base}"
  full=b.ps(allcmd,project,e);compact=b.ps(over,project,e); assert not (full.returncode or compact.returncode)
  shas=re.findall(rb'(?m)^([a-f0-9]{40}) ',compact.stdout)
  if tuple(shas) in seen:continue
  seen.add(tuple(shas));chosen=shas[len(shas)//2].decode()
  detail=f'git show -s --format=fuller {chosen}'; dr=b.ps(detail,project,e);assert not dr.returncode and dr.stdout.strip() in full.stdout and all(x in full.stdout for x in shas)
  total=lambda cmd,p:b.tok(cmd.encode())+b.tok(p.stdout)
  rows.append(dict(project=project.name,revision=base,limit=n,available_commits=len(shas),full_history_request_response=total(allcmd,full),
   overview_request_response=total(over,compact),detail_request_response=total(detail,dr),both=total(over,compact)+total(detail,dr),retrieved_fuller_exact=True))
b.save(out/'native-git.json',dict(revision='fea3b09',rows=rows,decision='Use native overview plus exact SHA detail when that is what the user needs. No new adapter Git syntax or default information loss.'))
print(json.dumps({'controls':len(b.read(out/'scope-controls.json')),'git':rows}))
