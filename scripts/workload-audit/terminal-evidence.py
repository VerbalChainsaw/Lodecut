"""Native PowerShell hook replay for structured terminal evidence. Only writes in the supplied corpus directory.
prepare ROOT; run ROOT CASE raw|old|default|view|query|native-save|native-query; verify ROOT REPORT.
Use an empty ROOT with install.ps1-created profiles 'raw' (1.2.0) and 'candidate2' (RC).
Run each one-shot producer once; only queries read its stored evidence. Send raw/old/view/query through the actual tool's cap.
"""
from pathlib import Path as P
import json,os,sys,subprocess as sp,re,hashlib,secrets,time,shutil
import tiktoken
from fixtures import run_stress
enc=tiktoken.get_encoding("o200k_base")
def tok(b):return len(enc.encode_ordinary(b.decode("utf8","replace")))
def sha(b):return hashlib.sha256(b).hexdigest()
def save(p,v):p.write_text(json.dumps(v,indent=2),encoding='utf8')
def read(p):return json.loads(p.read_text('utf8'))
def ps(c,cwd,env,data=None):return sp.run(['pwsh','-NoLogo','-NoProfile','-NonInteractive','-Command',c],cwd=cwd,env=env,input=data,capture_output=True,timeout=40)
def q(s):return "'"+str(s).replace("'","''")+"'"
def env_for(root,case,mode):
 e={**os.environ,'CI':'1','NO_COLOR':'1','FORCE_COLOR':'0','CODEX_RTK_STATE_DIR':str(root/'store'/case/mode)}
 for k in ['CODEX_RTK_DISABLE','CODEX_RTK_RECALL_DISABLE','RTK_RECALL','RTK_TEE','NODE_TEST_CONTEXT']: e.pop(k,None)
 return e
def actual_hook(profile,cmd,wd,env):
 hook=read(profile/'hooks.json')['hooks']['PreToolUse'][0]['hooks'][0]['command']
 p=ps(hook,wd,env,json.dumps({'hook_event_name':'PreToolUse','tool_name':'Bash','tool_input':{'command':cmd}}).encode())
 assert not p.returncode and not p.stderr,p.stderr
 return json.loads(p.stdout)['hookSpecificOutput']['updatedInput']['command'] if p.stdout.strip() else ''
def prepare(root):
 p=root/'gold-fixtures'; p.mkdir()
 hist={};run_stress(lambda name,data,*a,**kw:hist.update({name:data}))
 for name in ['csv','xml','json']:
  wd=p/name;wd.mkdir()
  entry='id-0600' if name=='csv' else 'test-0500' if name=='xml' else 'id-0500'
  mark='verdict-'+secrets.token_hex(6)
  if name=='csv': raw='id,kind,result\n'+''.join(f'id-{n:04},test,{mark if n==600 else "ok"}\n' for n in range(1200))
  elif name=='xml':raw=hist['large XML'].replace('name="test-0500">ok','name="test-0500">'+mark)
  else:raw=hist['large JSON'].replace('"message": "identical payload", "id": "id-0500"','"message": "'+mark+'", "id": "id-0500"')
  (wd/'payload').write_bytes(raw.encode())
  save(wd/'question.json',dict(key=entry,answer=mark))
  save(wd/'package.json',{'private':True,'scripts':{'test':'node data.cjs'}})
  (wd/'data.cjs').write_text("const fs=require('node:fs');fs.appendFileSync('runs-'+process.env.BENCH_MODE,'1\\n');fs.writeSync(1,fs.readFileSync('payload'));",encoding='utf8')
def run(root,name,kind):
 wd=root/'gold-fixtures'/name; profile=root/('raw' if kind in ('old','raw','native-save','native-query') else 'candidate2'); exe=profile/'skills/rtk-output/rtk-codex.exe'; rec=wd/('result-'+kind+'.json')
 assert not rec.exists(), f'already recorded {name}/{kind} (prepare a fresh run for a fresh comparison)'
 base_kind='view' if kind=='query' else 'native-save' if kind=='native-query' else kind
 e=env_for(root,name,base_kind); e['BENCH_MODE']=base_kind
 a=read(wd/'question.json');key=a['key'];command='npm test'; forced=''
 if kind=='view':command+=' # rtk-evidence'
 elif kind=='raw': e['CODEX_RTK_DISABLE']='1'
 elif kind=='native-save':command='npm test > captured.txt'
 elif kind=='native-query':command=f"$s=[IO.File]::ReadAllText((Resolve-Path captured.txt)); $i=$s.IndexOf('{key}'); $s.Substring($i-80,170)"
 elif kind=='query':
  v=(wd/'view.stdout').read_bytes()
  h=re.search(rb'\[full output: (.*?) --full\]',v); assert h,v[:200]
  command=h[1].decode()+' --find '+q(key)
 wrap=actual_hook(profile,command,wd,e)
 if kind in ('view','default','old'):assert wrap
 else: assert not wrap,(kind,wrap)
 count=wd/('runs-'+base_kind)
 before=len(count.read_text().splitlines()) if count.exists() else 0
 line=wrap or (command+'\nexit $LASTEXITCODE' if kind in ('raw','native-save') else command)
 start=time.monotonic(); r=ps(line,wd,e); ms=round(1000*(time.monotonic()-start),1)
 after=len(count.read_text().splitlines()) if count.exists() else 0
 assert r.returncode==0 and not r.stderr,(r.returncode,r.stderr)
 assert after-before==(0 if kind in ('query','native-query') else 1),(kind,before,after)
 (wd/(kind+'.stdout')).write_bytes(r.stdout)
 save(rec,dict(command=command,hook_rewrite=bool(wrap),request_tokens=tok(command.encode()),stdout_tokens=tok(r.stdout),stdout_sha=sha(r.stdout),stdout_bytes=len(r.stdout),stderr_bytes=len(r.stderr),status=r.returncode,producer_calls=after-before,elapsed_ms=ms))
 sys.stdout.buffer.write(r.stdout)
def verify(root,report):
 result={}
 for name in ('csv','xml','json'):
  wd=root/'gold-fixtures'/name; a=read(wd/'question.json'); cases={k:read(wd/('result-'+k+'.json')) for k in ('raw','old','default','view','query','native-save','native-query')}
  raw,default,view,query,*_=[(wd/(k+'.stdout')).read_bytes() for k in ('raw','default','view','query')]
  assert raw==default and a['answer'].encode() in raw and a['answer'].encode() not in view and a['answer'].encode() in query and a['answer'].encode() in (wd/'native-query.stdout').read_bytes()
  assert len(query)<650
  handle=re.search(rb'recall ([a-f0-9]{32}) --full',view)[1].decode()
  exe=root/'candidate2/skills/rtk-output/rtk-codex.exe'
  before=(wd/'runs-view').read_bytes(); p=sp.run([str(exe),'recall',handle,'--full'],capture_output=True,env=env_for(root,name,'view'))
  assert len(before.splitlines())==1 and p.returncode==0 and p.stdout==raw and not p.stderr and before==(wd/'runs-view').read_bytes()
  def total(*keys):return sum(cases[k]['request_tokens']+cases[k]['stdout_tokens'] for k in keys)
  result[name]=dict(commands=cases,raw_full_command_plus_response=total('raw'),view_plus_one_query_all_requests_and_responses=total('view','query'),explicit_native_save_and_slice_all_requests_and_responses=total('native-save','native-query'),default_exact=True,full_exact=True,unseen_answer_recovered=True,producer_reruns=0,answer=a['answer'])
 save(report,dict(baseline=sha((root/'raw/skills/rtk-output/rtk-codex.exe').read_bytes()),candidate=sha((root/'candidate2/skills/rtk-output/rtk-codex.exe').read_bytes()),tokenizer=f'tiktoken {tiktoken.__version__} o200k_base',accounting="Commands and exact returned bodies, before host truncation; host-visible comparison is a distinct receipt. Native-save tests deliberate prior redirection. No model billing/paid session or unscripted task inference.",cases=result))
if __name__=='__main__':
 cmd=sys.argv[1];root=P(sys.argv[2]).resolve()
 if cmd=='prepare':prepare(root)
 elif cmd=='run':run(root,*sys.argv[3:])
 elif cmd=='verify':verify(root,P(sys.argv[3]))
