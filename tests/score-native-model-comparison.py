"""Score native model-pair receipts without further model calls. Emits aggregates only."""
import hashlib,json,re,sys
from pathlib import Path
root=Path(sys.argv[1]);g=json.loads((root/'oracle.json').read_text(encoding='utf-8-sig'))
def read(p):return json.loads(p.read_text(encoding='utf-8-sig'))
def score(answer):
 try:a=json.loads(answer)
 except ValueError:
  m=re.fullmatch(r'\s*```(?:json)?\s*(.*?)\s*```\s*',answer,re.S)
  try:a=json.loads(m[1]) if m else {}
  except ValueError:a={}
 if not isinstance(a,dict):a={}
 first=a.get('first'); first=first if isinstance(first,dict) else {}; answers=a.get('records');answers=answers if isinstance(answers,dict) else {}
 wrong=['first.'+k for k,v in g['first'].items() if first.get(k)!=v]
 for key,vals in g['records'].items():
  val=answers.get(key);val=val if isinstance(val,dict) else {}
  wrong.extend(key+'.'+k for k,v in vals.items() if val.get(k)!=v)
 if 'absent_subject' not in a or a['absent_subject'] is not None:wrong.append('absent_subject')
 return 20-len(wrong),wrong
models={'sol':'gpt-6.2-sol','terra':'gpt-6.1-terra','luna':'gpt-6-luna'}
results={}
for m,model in models.items():
 results[m]={}
 for arm in ('raw','compact'):
  d=root/(m+'-'+arm);r=read(d/'receipt.json');assert r['state']=='settled' and r['reported_model_effort'] and all(x==[model,'high'] for x in r['reported_model_effort'])
  trace=r['producer_trace'];events=[json.loads(l) for l in (d/'events.jsonl').read_text(encoding='utf-8-sig').splitlines()];calls=[e['item'] for e in events if e.get('type')=='item.completed' and e.get('item',{}).get('type')=='command_execution'];assert len(calls)==len(trace) and all(x.get('exit_code')==0 and hashlib.sha256(x['aggregated_output'].encode()).hexdigest()==t['sha256'] for x,t in zip(calls,trace))
  u=r['usage'];a,w=score(r['answer']);n=u['input_tokens'];c=u['cached_input_tokens'];assert 0<=c<=n
  results[m][arm]=dict(model=model,effort='high',accuracy=a,denominator=20,mismatch=w,actual_input=n,cached=c,uncached=n-c,output=u['output_tokens'],reasoning_output=u.get('reasoning_output_tokens'),tools=len(trace),tool_bytes=sum(t['bytes'] for t in trace),elapsed_s=r['elapsed_s'],exact_tool_text=True)
# For historic Flash receipts with length-only records, the separately re-read native journal proof supplies exact hashes.
proof={}
if (root/'flash-tool-proof.jsonl').exists():
 proof={x['arm']:x for x in [json.loads(l) for l in (root/'flash-tool-proof.jsonl').read_text(encoding='utf-8-sig').splitlines()]}
if all((root/('flash-'+arm)/'flash-receipt.json').exists() for arm in ('raw','compact')):
 results['flash']={}
 for arm in ('raw','compact'):
  d=root/('flash-'+arm);r=read(d/'flash-receipt.json');assert r['model']==dict(provider='deepseek-official',model='deepseek-flash',reasoningEffort='max');q=r['requests'][0];assert q['reason']=='completed'
  trace=[json.loads(l) for l in (d/'trace.jsonl').read_text(encoding='utf8').splitlines()];assert len(trace)==len(q['calls'])==len(q['results']) and all(not x['isError'] and x['textBytes']==[t['bytes']] for x,t in zip(q['results'],trace))
  hashes=[x.get('textSha256',[None])[0] for x in q['results']]
  if any(x is None for x in hashes):hashes=[x['sha256'] for x in proof[arm]['results']];assert proof[arm]['exact']
  assert hashes==[x['sha256'] for x in trace]
  u=q['usage'];n=u['inputTokens']+u['cacheReadTokens']+u['cacheWriteTokens'];a,w=score(q['answer']);assert u['totalTokens']==n+u['outputTokens']
  results['flash'][arm]=dict(model='deepseek-official/deepseek-flash',effort='max',accuracy=a,denominator=20,mismatch=w,actual_input=n,cached=u['cacheReadTokens'],uncached=u['inputTokens'],cache_write=u['cacheWriteTokens'],output=u['outputTokens'],tools=len(trace),tool_bytes=sum(t['bytes'] for t in trace),elapsed_s=q['elapsedMs']/1000,exact_tool_text=True)
for m,r in results.items():r['input_reduction_pct']=round(100*(1-r['compact']['actual_input']/r['raw']['actual_input']),4)
print(json.dumps(results,indent=2))
