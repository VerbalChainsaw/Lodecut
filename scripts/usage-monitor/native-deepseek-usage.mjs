#!/usr/bin/env node
// Read-only numeric usage for one already-settled native DeepSeek turn.
// Pass the dedicated peer's own receipt JSON (sessionId/requestId/floor).
// Does not create a session, send a prompt, inspect other turns' content,
// persist raw journal records, or infer usage from absent fields.
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
import {homedir} from 'node:os';
import {readFileSync} from 'node:fs';
const args=process.argv.slice(2);
if(args.length<1||args.length>2)throw Error('usage: node native-deepseek-usage.mjs RECEIPT.json [existing-peer-script]');
const receipt=JSON.parse(readFileSync(args[0],'utf8'));
const {sessionId,requestId,floor}=receipt;
if(typeof sessionId!=='string'||typeof requestId!=='string'||!Number.isSafeInteger(floor)||floor<0)throw Error('Invalid request receipt');
const peer=args[1]??join(homedir(),'.dsh','scripts','dsh-agent-msg.mjs');
const {call}=await import(pathToFileURL(peer).href);
const rpc=async(method,request)=>{
 const result=await call('http://127.0.0.1:3080','3080',{cookieCache:true,timeoutMs:60000},method,{request});
 if(result.error)throw Error(method+': '+result.error.code);
 return result.value;
};
const projection=await rpc('session/projections',{sessionId});
if(!Number.isSafeInteger(projection?.asOfSeq))throw Error('No active session projection');
const events=[];
let before;
for(let pageIndex=0;pageIndex<32;pageIndex++){
 const page=await rpc('session/page',{address:{kind:'session',sessionId},throughSeq:projection.asOfSeq,beforeSeq:before,maxMessages:24});
 const chunk=page.records.filter(row=>row.type==='event').map(row=>row.event);
 for(const e of chunk)if(e.seq>=floor){
  // Keep only metadata and numeric usage, never message text or tool inputs.
  const d=e.data??{};
  if(e.type==='user/message'&&d.source?.kind==='user')events.push({seq:e.seq,time:e.time,type:e.type,requestId:d.source.rpcId});
  else if(e.type==='turn/start'||e.type==='turn/end')events.push({seq:e.seq,time:e.time,type:e.type,turn:d.turn,reason:d.reason?.kind});
  else if(e.type==='assistant/message')events.push({seq:e.seq,type:e.type,turn:d.turn,model:d.message?.source?.model,provider:d.message?.source?.provider,usage:d.usage?Object.fromEntries(['inputTokens','cacheReadTokens','cacheWriteTokens','outputTokens','totalTokens'].map(k=>[k,d.usage[k]])):null});
  else if(e.type==='tool/call'||e.type==='tool/result')events.push({seq:e.seq,type:e.type,turn:d.turn});
 }
 const first=chunk[0]?.seq;
 if(!page.hasMore||first===undefined||first<=floor)break;
 if(before!==undefined&&first>=before)throw Error('Journal page failed to advance');
 if(pageIndex===31)throw Error('Bounded journal read did not reach receipt floor');
 before=first;
}
events.sort((a,b)=>a.seq-b.seq);
const prompts=events.filter(e=>e.type==='user/message'&&e.requestId===requestId);
if(prompts.length!==1)throw Error('Exact request not uniquely observed');
const prompt=prompts[0];
const start=events.findLast(e=>e.type==='turn/start'&&e.seq<prompt.seq);
const end=start&&events.find(e=>e.type==='turn/end'&&e.turn===start.turn&&e.seq>prompt.seq);
if(!end||end.reason!=='completed')throw Error('Request has no completed turn');
const scoped=events.filter(e=>e.seq>start.seq&&e.seq<end.seq);
if(scoped.filter(e=>e.type==='user/message').length!==1)throw Error('Mixed or steered turn; cannot attribute usage');
const messages=scoped.filter(e=>e.type==='assistant/message');
if(!messages.length)throw Error('No assistant events');
const keys=['inputTokens','cacheReadTokens','cacheWriteTokens','outputTokens','totalTokens'];
const totals=Object.fromEntries(keys.map(k=>[k,0]));
let unknown=0;
for(const e of messages){
 if(!['deepseek-official','deepseek-account'].includes(e.provider)||!/^deepseek(?:[-/]|$)/i.test(e.model??''))throw Error('Unexpected provider/model');
 const u=e.usage;
 if(!u||keys.some(k=>!Number.isSafeInteger(u[k])||u[k]<0)||u.totalTokens!==u.inputTokens+u.cacheReadTokens+u.cacheWriteTokens+u.outputTokens){unknown++;continue}
 for(const k of keys)totals[k]+=u[k];
}
const result={turn:start.turn,providerModels:[...new Set(messages.map(e=>e.provider+'/'+e.model))],assistantMessages:messages.length,toolCalls:scoped.filter(e=>e.type==='tool/call').length,toolResults:scoped.filter(e=>e.type==='tool/result').length,elapsedMs:end.time-start.time,unknownUsageMessages:unknown,usage:unknown===0?totals:null,knownPartialUsage:unknown?totals:undefined,notes:'Native journal usage; inputTokens excludes cacheReadTokens/cacheWriteTokens under this receipt invariant. Total is cumulative per-message processed usage, not unique tokens or billing.'};
console.log(JSON.stringify(result,null,2));
if(unknown)process.exitCode=1;
