#!/usr/bin/env node
// Bounded real native Full Harness test. No API-only substitute or existing chat.
import {randomUUID,createHash} from 'node:crypto';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
import {homedir} from 'node:os';
import {readFileSync,writeFileSync,existsSync} from 'node:fs';
import {setTimeout as delay} from 'node:timers/promises';
const [trial,fixture,out,evidencePath,singlePromptPath]=process.argv.slice(2);
const singlePrompt=evidencePath==='--native-prompt-file';
if(singlePrompt&&!singlePromptPath)throw Error('Expected a prompt file');
if(!/^[ABCDEFGH][12]$/.test(trial??'')||!fixture||!out)throw Error('usage: node tests/native-paired-turns.mjs TRIAL FIXTURE OUTPUT.json [EVIDENCE.json]');
if(existsSync(out))throw Error('Existing trial receipt. Never submit a duplicate.');
const {call,modelCatalog}=await import(pathToFileURL(join(homedir(),'.dsh','scripts','dsh-agent-msg.mjs')).href);
const base='http://127.0.0.1:3080';
const rpc=async(method,args={})=>{const r=await call(base,'3080',{cookieCache:true,timeoutMs:60_000},method,args);if(r.error)throw Error(method+': '+r.error.code);return r.value};
const scoped=(m,r)=>rpc(m,{request:r});
const sessionId='session-maxwell-lodecut-ab-'+randomUUID();
const expected={provider:'deepseek-official',model:'deepseek-flash',reasoningEffort:'max'};
const sameModel=m=>m?.provider===expected.provider&&m?.model===expected.model&&m?.reasoningEffort===expected.reasoningEffort;
const catalog=await modelCatalog(rpc);
if(!sameModel(catalog.default))throw Error('Fresh session default not the pinned DeepSeek Flash Max; nothing sent');
const make=await scoped('session/create',{sessionId,cwd:fixture});
if(make?.sessionId!==sessionId)throw Error('Fresh session identity mismatch; nothing sent');
const projection=()=>scoped('session/projections',{sessionId});
const begin=await projection();
if(!Number.isSafeInteger(begin?.asOfSeq)||!sameModel(begin.values?.modelSelection?.next??catalog.default))throw Error('Fresh model selection unconfirmed');
const receipt={trial,mode:singlePrompt?'autonomous-native-single':evidencePath?'controlled-evidence':'autonomous-native',sessionId,fixture,model:expected,initialSeq:begin.asOfSeq,requests:[]};
const persist=()=>writeFileSync(out,JSON.stringify(receipt,null,2));
persist();
const initial=`Run a real public Lodecut evidence task now. Invoke your native pwsh tool to execute these four commands in the session working directory (actual calls, not a plan or a progress-only answer):
python run.py ${trial} search # raw
python run.py ${trial} history # raw
python run.py ${trial} compound # raw
python run.py ${trial} tiny # raw
Each command is read-only in the isolated benchmark. Run them separately; no other files, tools, model calls or edits. Read the actual results and reply with one JSON object: search_file (basename for the line containing return nativeFilesystem(resolved)), search_line (number), search_count (number of search result rows), history_first_id, history_first_subject, compound_line (exact matching return statement trimmed), tiny (number). Use null if unknown. Do not finish before executing the tools.`;
const follow=`Continue the same investigation using the evidence already displayed. Now return exactly one JSON object with row96_id, row96_subject, row114_id, row114_subject (1-indexed history rows), compound_tail (exact final Git history line from the compound report, including ID and subject), all_ids (array of ALL 114 historical commit IDs in original row order, no omissions). Use the original outputs if available. If a view is incomplete, recover exact missing data using the printed recall instructions, changing the invocation to python run.py ${trial} recall HANDLE FLAGS # raw (e.g. --table-dict-page N or --full); or rerun python run.py ${trial} history # raw / compound # raw if required. Maximum six native shell calls total this turn. Do not read any direct files, call other tools, or guess. If not recoverable return null/partial array honestly. Only JSON.`;
async function collect(floor,requestId){
 const p=await projection(); const events=[];let before;
 for(let i=0;i<36;i++){
  const page=await scoped('session/page',{address:{kind:'session',sessionId},throughSeq:p.asOfSeq,beforeSeq:before,maxMessages:24});
  const chunk=page.records.filter(r=>r.type==='event').map(r=>r.event);
  for(const e of chunk)if(e.seq>=floor)events.push(e);
  const first=chunk[0]?.seq;
  if(!page.hasMore||first===undefined||first<=floor)break;
  if(before!==undefined&&first>=before)throw Error('journal failed to advance');
  if(i===35)throw Error('journal exceeded bound');before=first;
 }
 events.sort((a,b)=>a.seq-b.seq);
 const prompt=events.filter(e=>e.type==='user/message'&&e.data?.source?.rpcId===requestId);
 if(prompt.length!==1)return null;
 const start=events.findLast(e=>e.type==='turn/start'&&e.seq<prompt[0].seq);
 const end=start&&events.find(e=>e.type==='turn/end'&&e.data?.turn===start.data?.turn&&e.seq>prompt[0].seq);
 if(!end)return null;
 const scope=events.filter(e=>e.seq>start.seq&&e.seq<end.seq);
 if(scope.filter(e=>e.type==='user/message'&&e.data?.source?.kind==='user').length!==1)throw Error('mixed native turn');
 const messages=scope.filter(e=>e.type==='assistant/message');
 const keys=['inputTokens','cacheReadTokens','cacheWriteTokens','outputTokens','totalTokens'];
 const usage=Object.fromEntries(keys.map(k=>[k,0]));let unknown=0;
 for(const e of messages){const d=e.data??{}, u=d.usage;
  if(d.message?.source?.provider!==expected.provider||d.message?.source?.model!==expected.model)throw Error('Wrong native provider/model in actual turn');
  if(!u||keys.some(k=>!Number.isSafeInteger(u[k])||u[k]<0)||u.totalTokens!==u.inputTokens+u.cacheReadTokens+u.cacheWriteTokens+u.outputTokens){unknown++;continue}
  for(const k of keys)usage[k]+=u[k];
 }
 const final=messages.findLast(e=>e.data?.message?.content?.some(x=>x.type==='text'&&x.text?.trim()));
 const answer=final?.data?.message?.content?.filter(x=>x.type==='text').map(x=>x.text).join('\n')??null;
 const calls=scope.filter(e=>e.type==='tool/call').map(e=>({name:e.data?.name,callId:e.data?.callId,input:e.data?.arguments??e.data?.input??e.data?.args??null}));
 const results=scope.filter(e=>e.type==='tool/result').map(e=>{const m=e.data?.message??{};const texts=m.content?.filter(x=>x.type==='text').map(x=>x.text)??[];return {callId:m.toolCallId,isError:m.isError??null,textBytes:texts.map(t=>Buffer.byteLength(t)),textSha256:texts.map(t=>createHash('sha256').update(t).digest('hex')),textPreview:texts.map(t=>t.slice(0,120)),marker:texts.map(t=>({search:t.includes('@LDC-RG-'),pages:t.includes('Paged records'),recall:t.includes('recall ')}))}});
 return {reason:end.data?.reason?.kind,turn:start.data?.turn,elapsedMs:end.time-start.time,assistantMessages:messages.length,usage:unknown?null:usage,unknownUsageMessages:unknown,calls,results,answer};
}
async function turn(body,label){
 const floor=(await projection()).asOfSeq,requestId=randomUUID();
 const record={label,requestId,floor,status:'submitting'};receipt.requests.push(record);persist();
 let accepted;
 try{accepted=await scoped('session/prompt',{sessionId,requestId,mode:'queue',content:[{type:'text',text:body}]})}catch(e){record.error=e.message;persist();throw Error('admission uncertain; do not retry')}
 if(accepted?.accepted!==true)throw Error('admission unconfirmed; do not retry');
 record.status='accepted';persist();
 const deadline=Date.now()+210_000;
 while(Date.now()<deadline){
   await delay(2500);const done=await collect(floor,requestId);
   if(done){Object.assign(record,done,{status:'settled'});persist();console.log(JSON.stringify({trial,label,reason:done.reason,usage:done.usage,tools:done.calls.length,elapsedMs:done.elapsedMs}));return done;}
 }
 record.status='pending-timeout';persist();throw Error('Turn still unverified after bounded wait; do not retry');
}
if(singlePrompt){
 const prompt=readFileSync(singlePromptPath,'utf8');
 const result=await turn(prompt,'single-task');
 if(result.reason!=='completed'||!result.usage||result.calls.length<1||result.calls.length>2||result.usage.totalTokens>500000){receipt.stop='Unexpected native tool admission, usage, or completion';persist();process.exitCode=1;}
}else if(evidencePath){
 const e=JSON.parse(readFileSync(evidencePath,'utf8'));if(e.trial!==trial)throw Error('Evidence trial mismatch');
 const blocks=Object.entries(e.initial??{}).map(([k,v])=>`=== ${k} ===\n${v}`).join('\n');
 const directFirst=`Read these actual public repository command results. This is a controlled reading task; all evidence needed for this question is supplied below. Do not call any tools or use external sources. Return exactly a JSON object with search_file (basename of the line containing return nativeFilesystem(resolved)), search_line (integer), search_count (number of search rows), history_first_id, history_first_subject, compound_line (exact matching return statement trimmed), tiny (integer). If unknown use null. Evidence:\n${blocks}`;
 const render=b=>b.length?b.map(x=>`Command: ${x.command}\n${x.text}`).join('\n'):"No additional evidence; use the prior tool results.";
 const selective=`Continue reading the same evidence. No tools or external sources. Return one JSON object with row96_id, row96_subject, row114_id, row114_subject (1-indexed records; known IDs 244ba3e and 28f84d7), compound_tail (exact compound report's final Git history line, commit 28f84d7). Supplemental exact evidence if needed:\n${render(e.selective??[])}`;
 const exhaustive=`Now a different question: return one JSON object {"all_ids":[...]} containing ALL 114 commit IDs in original history row order, without omissions. No tools or other sources. Use the earlier visible evidence plus any supplied continuation below. Supplemental exact evidence:\n${render(e.exhaustive??[])}`;
 for(const [label,body] of (e.prompts??[['initial',directFirst],['selective',selective],['exhaustive',exhaustive]])){
   const result=await turn(body,label);
   if(result.reason!=='completed'||!result.usage||result.calls.length!==0||result.usage.totalTokens>300000){receipt.stop='Unexpected tool, failure or excessive direct evidence processing';persist();process.exitCode=1;break;}
 }
}else{
 const first=await turn(initial,'initial');
 if(first.reason!=='completed'||!first.usage||first.usage.totalTokens>550000||first.calls.length<4||first.calls.length>6){receipt.stop='initial failure, missing/excessive calls or context processing';persist();process.exitCode=1;}
 else {await turn(follow,'withheld-and-exhaustive');}
}
