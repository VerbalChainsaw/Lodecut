#!/usr/bin/env node
// Read the already settled native benchmark receipts; never prompt or create a session.
// node tests/native-header-size.mjs REPORT_DIR [A1 D1 F1 ...]
import {readFileSync} from 'node:fs';
import {homedir} from 'node:os';
import {join} from 'node:path';
import {pathToFileURL} from 'node:url';
const [dir,...requested]=process.argv.slice(2);
if(!dir)throw Error('Expected benchmark receipt directory');
const {call}=await import(pathToFileURL(join(homedir(),'.dsh','scripts','dsh-agent-msg.mjs')).href);
const rpc=async(method,request)=>{const r=await call('http://127.0.0.1:3080','3080',{cookieCache:true,timeoutMs:20000},method,{request});if(r.error)throw Error(r.error.code);return r.value};
const trials=requested.length?requested:['A1','D1','F1'];
for(const trial of trials){
 if(!/^[ABCDEFG][12]$/.test(trial))throw Error('Invalid benchmark arm');
 const rec=JSON.parse(readFileSync(join(dir,`${trial}.json`),'utf8').replace(/^\uFEFF/,'')),req=rec.requests[0];
 if(!req||!rec.sessionId?.startsWith('session-maxwell-'))throw Error('Not a dedicated benchmark session');
 const s=rec.sessionId,p=await rpc('session/projections',{sessionId:s});
 let before;const events=[];
 for(let i=0;i<36;i++){
  const page=await rpc('session/page',{address:{kind:'session',sessionId:s},throughSeq:p.asOfSeq,beforeSeq:before,maxMessages:24});
  const c=page.records.filter(x=>x.type==='event').map(x=>x.event);events.push(...c.filter(e=>e.seq>=req.floor));
  if(!page.hasMore||!c.length||c[0].seq<=req.floor)break;
  if(i===35||before!==undefined&&c[0].seq>=before)throw Error('Journal scope incomplete');before=c[0].seq;
 }
 const v=events.sort((a,b)=>a.seq-b.seq), prompt=v.find(e=>e.type==='user/message'&&e.data?.source?.rpcId===req.requestId);
 if(!prompt)throw Error('Original prompt not found');
 const start=v.findLast(e=>e.type==='turn/start'&&e.seq<prompt.seq),end=start&&v.find(e=>e.type==='turn/end'&&e.data?.turn===start.data?.turn&&e.seq>prompt.seq);
 if(!end)throw Error('Original turn not settled');
 const scope=v.filter(e=>e.seq>=start.seq&&e.seq<=end.seq),h=scope.find(e=>e.type==='request/header')?.data?.header;
 if(!Array.isArray(h?.tools)||h.config?.provider!=='deepseek-official'||h.config?.model!=='deepseek-flash')throw Error('Missing or wrong native request header');
 const textBytes={};
 for(const e of scope.filter(e=>['system/message','user/message'].includes(e.type))){const d=e.data.message??e.data,k=d.source?.kind??'unknown';textBytes[k]=(textBytes[k]??0)+(d.content??[]).reduce((r,b)=>r+Buffer.byteLength(b.text??''),0)}
 const groups={};
 for(const t of h.tools){const n=t.name??t.function?.name??'',g=n==='pwsh'?'pwsh':n.startsWith('mcp__')?'mcp':n==='capabilities'?'capabilities':'other';const part=groups[g]??={n:0,bytes:0};part.n++;part.bytes+=Buffer.byteLength(JSON.stringify(t))}
 console.log(JSON.stringify({trial,toolCount:h.tools.length,toolHeaderBytes:Buffer.byteLength(JSON.stringify(h.tools)),groups,textBytes,input:req.usage?req.usage.inputTokens+req.usage.cacheReadTokens+req.usage.cacheWriteTokens:null}));
}
