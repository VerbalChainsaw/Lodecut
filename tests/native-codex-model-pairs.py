"""Matched native Codex model trials using the existing real public ripgrep corpus.
Requires authorized model use; no unattended run. Six sessions, one at each arm/model.
python tests/native-codex-model-pairs.py CANDIDATE RIPGREP_CHECKOUT REPORT_DIR [sol|terra|luna]
Use flash-fixtures alone to prepare matching native Flash fixtures without submitting.
"""
import hashlib,json,os,re,subprocess,sys,time,concurrent.futures
from pathlib import Path
from datetime import datetime,timedelta
exe,repo,out=map(lambda x:Path(x).resolve(),sys.argv[1:4]);models={'sol':'gpt-6.2-sol','terra':'gpt-6.1-terra','luna':'gpt-6-luna'}
selected=sys.argv[4:] or list(models)
assert (selected==["flash-fixtures"] or all(x in models for x in selected)) and len(set(selected))==len(selected)
pin='af60c2de9d85e7f3d81c78601669468cf02dabab'
def git(*a):return subprocess.check_output(['git','-C',str(repo),*a])
assert git('rev-parse','HEAD').decode().strip()==pin
rows=[]
for line in git('log','-n','260','--format=%H%x09%ad%x09%s','--date=short',pin).decode().splitlines():
    h,d,s=line.split('\t',2);rows.append(dict(commit=h[:12],date=d,subject=s))
assert len(rows)==260 and len({r['commit'] for r in rows})==260
records=rows[:130]; targets=[rows[i] for i in (75,82,89,96,103,110,117,124)]; outside=rows[200]['commit']
raw=b''.join((json.dumps(r,ensure_ascii=False,separators=(',',':'))+'\n').encode() for r in records)
assert all(x['commit'].encode() in raw for x in targets) and outside.encode() not in raw
# Same natural-language question in both arms; supplied IDs are lookup keys, not scored answers.
question=f'''This is a controlled native tool-use benchmark on public ripgrep history. Do not read any other files, use network, invoke other models/subagents, or modify the project. First execute exactly `python run.py first` in your current directory. This returns the real history, either raw or a recoverable presentation. Find the first record's exact commit, date and subject, plus date and subject for these eight IDs: {', '.join(x['commit'] for x in targets)}. Is there a record for {outside}? Return null as its subject if absent. If the evidence is incomplete, use one exact batch `python run.py lookup {' '.join(x['commit'] for x in targets)} {outside}`; do not rerun first, inspect the driver, or call any other tool. Return only JSON with keys first (object commit,date,subject), records (object mapping each requested ID to {{date,subject}}), absent_subject. Preserve exact text. Unknown is null; do not invent.''' 
gold={'first':records[0],'records':{x['commit']:{'date':x['date'],'subject':x['subject']} for x in targets},'absent_subject':None}
out.mkdir(parents=True,exist_ok=True)
if (out/'question.txt').exists():assert (out/'question.txt').read_text(encoding='utf8')==question
else:(out/'question.txt').write_text(question,encoding='utf8')
if (out/'oracle.json').exists():
    assert json.loads((out/'oracle.json').read_text())==gold
else:(out/'oracle.json').write_text(json.dumps(gold,ensure_ascii=False),encoding='utf8')
# Keep the test profile and CLI login; do not copy credentials into a test home.
node=Path(os.environ['ProgramFiles'])/'nodejs/node.exe';cli=node.parent/'node_modules/@openai/codex/bin/codex.js'
assert node.is_file() and cli.is_file()
DRIVER='''import hashlib,json,os,pathlib,re,subprocess,sys,time
cwd=pathlib.Path(__file__).resolve().parent;conf=json.loads((cwd/'control.json').read_text());raw=(cwd/'history.ndjson').read_bytes();env={**os.environ,'LODECUT_STATE_DIR':str(cwd/'state')}
for k in ('LODECUT_DISABLE','LODECUT_RECALL_DISABLE','RTK_RECALL','RTK_TEE'):env.pop(k,None)
mode=sys.argv[1]; exe=conf['exe'];args=sys.argv[2:];producer=[sys.executable,'-c','import pathlib;import sys;sys.stdout.buffer.write(pathlib.Path("history.ndjson").read_bytes())']
def run(a):
 p=subprocess.run(a,cwd=cwd,env=env,capture_output=True,timeout=20);assert p.returncode==0,(p.returncode,p.stderr[:100]);return p.stdout
if mode=='first' and not args:
 result=run([exe,'run','--pages-preview','--',*producer]) if conf['arm']=='compact' else run(producer)
 assert (b'Selective preview' in result)==(conf['arm']=='compact')
elif mode=='lookup' and args and len(args)<=9 and all(re.fullmatch(r'[a-f0-9]{12}',v) for v in args):
 expected=b''.join(l+b'\\n' for l in raw.splitlines() if json.loads(l)['commit'] in args)
 if conf['arm']=='compact':result=run([exe,'recall',hashlib.sha256(raw).hexdigest()[:32],'--grep','|'.join(args)])
 else:result=expected
 assert result==expected
 # Explicit existence receipt for the supplied IDs, including genuine out-of-window control.
 result+=('\\nLookup complete; matched '+str(len(expected.splitlines()))+' of '+str(len(args))+' unique IDs. Unmatched IDs: '+','.join(v for v in args if v.encode() not in expected)+'\\n').encode()
else:raise SystemExit('Invalid invocation')
with (cwd/'trace.jsonl').open('a',encoding='utf8') as f:f.write(json.dumps({'mode':mode,'args':args,'bytes':len(result),'sha256':hashlib.sha256(result).hexdigest()})+'\\n')
sys.stdout.buffer.write(result)
'''
if selected==["flash-fixtures"]:
    # Preparing a Flash comparison does not send a provider request.
    # Disable the existing native output overlay for both arms using its documented raw suffix.
    full_prompt=question.replace("python run.py first`", "python run.py first # raw`").replace(f"{outside}`; do not rerun",f"{outside} # raw`; do not rerun")
    for arm in ("raw","compact"):
        d=out/("flash-"+arm);d.mkdir()
        (d/"history.ndjson").write_bytes(raw);(d/"run.py").write_text(DRIVER,encoding="utf8")
        (d/"control.json").write_text(json.dumps({"exe":str(exe),"arm":arm}),encoding="utf8")
        (d/"prompt.txt").write_text(full_prompt,encoding="utf8")
    sys.exit(0)

def score(answer):
 try:a=json.loads(answer)
 except Exception:return 0,20,['invalid-json']
 wrong=[];g=gold
 for k,v in g['first'].items():
  if not isinstance(a.get('first'),dict) or a['first'].get(k)!=v:wrong.append('first.'+k)
 for id,rec in g['records'].items():
  for k,v in rec.items():
   if not isinstance(a.get('records'),dict) or not isinstance(a['records'].get(id),dict) or a['records'][id].get(k)!=v:wrong.append(id+'.'+k)
 if 'absent_subject' not in a or a['absent_subject'] is not None:wrong.append('absent_subject')
 return 20-len(wrong),20,wrong

def verify_model(thread_id,model):
 # Only inspect the exact session written by this test, not other chats.
 if not re.fullmatch(r'[0-9a-f-]{36}',thread_id or ''):return None
 base=Path(os.environ.get('CODEX_HOME',str(Path.home()/'.codex')))/'sessions'
 for offset in (0,1,-1):
  day=datetime.now()+timedelta(days=offset);d=base/day.strftime('%Y')/day.strftime('%m')/day.strftime('%d')
  for p in d.glob('*'+thread_id+'.jsonl'):
   reported=[]
   for line in p.read_text(encoding='utf-8-sig').splitlines():
    try:event=json.loads(line)
    except ValueError:continue
    if event.get('type')=='turn_context':
     data=event.get('payload',{});reported.append((data.get('model'),data.get('effort') or data.get('reasoning_effort')))
   if reported:return reported
 return None

def run_one(family,arm):
 key=f'{family}-{arm}';folder=out/key
 if folder.exists():raise RuntimeError('Previous attempt exists; reconcile before retry: '+key)
 folder.mkdir();(folder/'history.ndjson').write_bytes(raw);(folder/'run.py').write_text(DRIVER,encoding='utf8');(folder/'control.json').write_text(json.dumps({'exe':str(exe),'arm':arm}),encoding='utf8')
 model=models[family]; receipt={'family':family,'model_requested':model,'effort_requested':'high','arm':arm,'state':'submitting','pin':pin,'raw_bytes':len(raw)}
 path=folder/'receipt.json'
 def save():path.write_text(json.dumps(receipt,indent=2),encoding='utf8')
 save(); t=time.monotonic()
 cmd=[str(node),str(cli),'exec','--json','--ignore-user-config','--no-subagents','--disable','multi_agent_v2','--disable','hooks','--approve-for-me','--skip-git-repo-check','--cd',str(folder),'-m',model,'-c','model_reasoning_effort="high"','-']
 try:
  # Native CLI authentication is ChatGPT subscription. No API key supplied.
  with (folder/'events.jsonl').open('wb') as stdout,(folder/'stderr.txt').open('wb') as stderr:
   p=subprocess.run(cmd,input=question.encode(),stdout=stdout,stderr=stderr,cwd=folder,timeout=210)
  receipt['exit']=p.returncode
 except subprocess.TimeoutExpired:
  receipt['state']='timeout-uncertain';save();return receipt
 events=[]
 for line in (folder/'events.jsonl').read_text(encoding='utf-8-sig',errors='replace').splitlines():
  try:events.append(json.loads(line))
  except ValueError:pass
 begin=next((e for e in events if e.get('type')=='thread.started'),{});thread=begin.get('thread_id');receipt['thread_id']=thread
 done=[e for e in events if e.get('type')=='turn.completed'];receipt['usage']=done[-1].get('usage') if len(done)==1 else None
 reported=verify_model(thread,model);receipt['reported_model_effort']=reported
 receipt['model_verified']=bool(reported and all(x[0]==model and x[1]=='high' for x in reported))
 tools=[e['item'] for e in events if e.get('type')=='item.completed' and e.get('item',{}).get('type')=='command_execution'];receipt['native_commands']=len(tools)
 answers=[e['item']['text'] for e in events if e.get('type')=='item.completed' and e.get('item',{}).get('type')=='agent_message'];answer=answers[-1] if answers else '';receipt['answer']=answer
 trace=folder/'trace.jsonl';receipt['producer_trace']=[json.loads(x) for x in trace.read_text().splitlines()] if trace.exists() else []
 receipt['native_output_exact']=bool(tools) and len(tools)==len(receipt['producer_trace']) and all(t.get('exit_code')==0 and hashlib.sha256(t.get('aggregated_output','').encode()).hexdigest()==v['sha256'] for t,v in zip(tools,receipt['producer_trace']))
 receipt['score'],receipt['denominator'],receipt['mismatches']=score(answer)
 receipt['elapsed_s']=round(time.monotonic()-t,2);receipt['state']='settled' if receipt['exit']==0 and len(done)==1 else 'failed';save();return receipt

def pair(family):
 order=['compact','raw'] if family=='terra' else ['raw','compact']
 result=[]
 for arm in order:
  r=run_one(family,arm);result.append(r)
  # Unsupported model, unknown turn, or failed native admission is not a reason to spend again.
  if r['state']!='settled' or not r.get('model_verified') or not r.get('native_output_exact'):break
 return result
with concurrent.futures.ThreadPoolExecutor(max_workers=len(selected)) as pool:
 futures={pool.submit(pair,m):m for m in selected}
 for f in concurrent.futures.as_completed(futures):
  try:
   for r in f.result():print(json.dumps({k:r.get(k) for k in ('family','arm','state','model_verified','reported_model_effort','usage','native_commands','native_output_exact','producer_trace','score','denominator','mismatches','elapsed_s')},ensure_ascii=False),flush=True)
  except Exception as e:print(json.dumps({'family':futures[f],'failure':str(e)}),flush=True)
