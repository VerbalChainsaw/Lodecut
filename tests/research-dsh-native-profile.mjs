// Actual installed native AgentLoop + registry + real pwsh, with an in-process
// Flash-shaped fake transport. No external network, credentials, or user profile.
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import os from "node:os";
import {pathToFileURL} from "node:url";
const [base,report]=process.argv.slice(2);
if(!base||!report)throw Error("Usage: node tests/research-dsh-native-profile.mjs SDK_ROOT REPORT");
for(const key of Object.keys(process.env))if(/^(DEEPSEEK_|OPENAI_|ANTHROPIC_|GEMINI_|COPILOT_|DSH_HOME|LODECUT_|RTK_)/.test(key))delete process.env[key];
const dir=await fs.mkdtemp(path.join(os.tmpdir(),"lc-native-profile-"));
process.env.DSH_HOME=dir;
process.env.HTTP_PROXY="http://127.0.0.1:1";process.env.HTTPS_PROXY="http://127.0.0.1:1";
const wire=[];
let expectedRequest=0;
globalThis.fetch=async(url,init)=>{
 assert.equal(new URL(url).hostname,"lodecut-fixture.invalid");
 const body=JSON.parse(init.body);wire.push(body);expectedRequest++;
 const first=expectedRequest%2===1;
 const frames=[{type:"message_start",message:{id:"msg_fixture_"+expectedRequest,type:"message",role:"assistant",model:"deepseek-flash",content:[],stop_reason:null,stop_sequence:null,usage:{input_tokens:1,output_tokens:0}}}];
 if(first){
   frames.push({type:"content_block_start",index:0,content_block:{type:"tool_use",id:"toolu_fixture_"+expectedRequest,name:"pwsh",input:{}}},
   {type:"content_block_delta",index:0,delta:{type:"input_json_delta",partial_json:JSON.stringify({command:"[Console]::Write((Get-Content -LiteralPath fixture.txt -Raw))",description:"Read synthetic fixture",workdir:dir})}});
 }else{
   frames.push({type:"content_block_start",index:0,content_block:{type:"text",text:""}},
   {type:"content_block_delta",index:0,delta:{type:"text_delta",text:"fixture complete"}});
 }
 frames.push({type:"content_block_stop",index:0},{type:"message_delta",delta:{stop_reason:first?"tool_use":"end_turn",stop_sequence:null},usage:{output_tokens:1}},{type:"message_stop"});
 return new Response(frames.map(x=>"event: "+x.type+"\ndata: "+JSON.stringify(x)+"\n\n").join(""),{status:200,headers:{"content-type":"text/event-stream"}});
};
const imp=n=>import(pathToFileURL(path.join(path.resolve(base),n,"lib/index.js")));
const {Context}=await imp("cordis");
const root=new Context();
const load=async(n,c)=>{const mod=await imp(n);await root.plugin(mod.default??mod,c);};
const handles=[];
try {
 await fs.writeFile(path.join(dir,"fixture.txt"),"exact offline fixture value\n");
 await load("cordis-plugin-loader",{baseUrl:pathToFileURL(path.join(dir,"fixture.mjs")).href});
 await load("dsh-session-persistence-jsonl",{root:path.join(dir,"sessions"),compression:"none"});
 await load("dsh-session-data-persisted");
 await load("dsh-session-projection");
 await load("dsh-session-store");
 await load("dsh-agent");
 await load("dsh-fs-local");
 await load("dsh-working-directory");
 await load("dsh-system-prompt");
 await load("dsh-tools");
 await load("dsh-tool-registry-native");
 await load("dsh-subprocess-local");
 await load("dsh-pwsh-local",{maxOutputBytes:16000});
 await load("dsh-shell-env");
 await load("dsh-tool-pwsh",{enableRunInBackground:false,promoteOnTimeout:false});
 await load("dsh-tool-fs",{read:true,readImage:false,write:true,edit:true});
 await load("dsh-tool-fs-search",{sampleOverCapGlobResults:false});
 await load("dsh-llm");
 const llm=await imp("dsh-llm"),ds=await imp("dsh-llm-deepseek");
 const config=ds.resolveAdapterOptions({baseURL:"https://lodecut-fixture.invalid/anthropic",maxTokens:128,streamIdleTimeoutMs:5000});
 const adapter=new ds.DeepSeekAdapter({options:()=>config,resolveAuth:async()=>({headers:{},credentialHeaders:{}}),resolveUserId:()=>"synthetic-fixture",resolveFiles:()=>new ds.DeepSeekFileStore({index:new ds.DeepSeekUploadIndex(path.join(dir,"files.json")),fetch:globalThis.fetch}),prepareExtensions:async()=>({fields:{},accept:async()=>{}})});
 root.llm.registerAdapter(["deepseek-official"],adapter);
 await load("dsh-agent-loop",{maxParallelToolCalls:2});
 assert.ok(root.agents&&root.agentLoop&&root.tools);
 const fullNames=root.tools.getAll().map(t=>t.name);
 assert.ok(fullNames.includes("pwsh")&&fullNames.includes("read")&&fullNames.includes("write"),fullNames);
 const cases=[];
 for(const name of ["full","slim"]){
  const h=await root.agents.create({sessionId:"research-native-"+name,meta:{cwd:dir},agentOptions:{provider:"deepseek-official",model:"deepseek-flash"},setup:ctx=>{if(name==="slim")ctx.tools.restrict({allow:["pwsh","read"]});}});
  handles.push(h);const agent=h.agent;
  const declared=root.tools.getAll(agent).map(t=>t.name);
  if(name==="slim"){assert.deepEqual([...declared].sort(),["pwsh","read"]);assert.equal(root.tools.get("write",agent),undefined);}
  else assert.ok(declared.includes("write"));
  const before=wire.length;
  agent.followup(llm.createUserMessage({source:{kind:"user"},content:[{type:"text",text:"Read the local synthetic fixture using pwsh."}]}));
  // Observe one finite turn, never reissue it. A timed failure aborts only this disposable Agent.
  const end=Date.now()+15000;
  let events;
  for(;;){
   events=agent.session.snapshotEvents();
   if(events.some(e=>e.type==="turn/end"))break;
   if(Date.now()>end)throw Error("Offline native Agent turn did not settle");
   await new Promise(r=>setTimeout(r,35));
  }
  const headers=events.filter(e=>e.type==="request/header").map(e=>e.data.header);
  assert.equal(headers.length,1,events.map(e=>e.type));
  assert.equal(wire.length,before+2);
  for(const header of headers)assert.deepEqual(header.tools.map(t=>t.name).sort(),[...declared].sort()); for(const payload of wire.slice(before,before+2))assert.deepEqual(payload.tools.map(t=>t.name).sort(),[...declared].sort());
  const outs=events.filter(e=>e.type==="tool/result"||e.type==="tool/result-committed"||e.type==="tool/results");
  const second=JSON.stringify(wire[before+1].messages);
  assert.ok(second.includes("exact offline fixture value"),"actual real tool result missing at next request");
  if(name==="slim"){
   // Deliberate unavailable call must not create a file or widen the scope.
   const result=await root.tools.execute({agent,calls:[{type:"tool-call",id:"toolu_denied_write",name:"write",arguments:JSON.stringify({path:path.join(dir,"should-not-exist"),content:"bad"})}],signal:new AbortController().signal});
   assert.equal(result.results[0].result.isError,true);
   await assert.rejects(fs.stat(path.join(dir,"should-not-exist")));
  }
  cases.push({name,registered_tools:declared.length,header_tools:headers[0].tools.length,header_schema_bytes:Buffer.byteLength(JSON.stringify(headers[0].tools)),actual_mock_wire_requests:2,exact_native_shell_result:true,denied_unavailable_write:name==="slim",no_model_calls:true});
 }
 assert.ok(root.tools.getAll().some(t=>t.name==="write"),"global tools unexpectedly changed");
 await fs.writeFile(report,JSON.stringify({sdk:"0.3.0-rc.4",scope:"actual disposable native AgentLoop and registered shell/fs/search plugins; mocked provider",provider_live:false,cases},null,2)+"\n");
 console.log(JSON.stringify(cases));
}finally{
 for(const h of handles.reverse())await h.dispose();
 await root.fiber.dispose();
 await fs.rm(dir,{recursive:true,force:true});
}
