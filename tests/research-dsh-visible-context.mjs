/** Actual DSH native read/grep/glob + actual installed RTK Workbench + observer.
 * Only a disposable home, copied executable and in-process fixture provider.
 * Reports numeric metadata and independently verified exact answers, never text.
 */
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import os from "node:os";
import {pathToFileURL} from "node:url";
import {spawnSync} from "node:child_process";
const [base,exe0,workbench0,rtk0,report0]=process.argv.slice(2);
if(!base||!exe0||!workbench0||!rtk0||!report0)throw Error("SDK_ROOT LODECUT WORKBENCH_MODULE RTK_BINARY REPORT");
const exe=path.resolve(exe0),workbench=path.resolve(workbench0),rtk=path.resolve(rtk0),report=path.resolve(report0),sdk=path.resolve(base);
for(const key of Object.keys(process.env))if(/^(DEEPSEEK_|OPENAI_|ANTHROPIC_|GEMINI_|COPILOT_|DSH_HOME|LODECUT_|RTK_)/.test(key))delete process.env[key];
const dir=await fs.mkdtemp(path.join(os.tmpdir(),"lc-native-context-"));
process.env.DSH_HOME=dir;process.env.LODECUT_STATE_DIR=path.join(dir,"state");
process.env.HTTP_PROXY="http://127.0.0.1:1";process.env.HTTPS_PROXY="http://127.0.0.1:1";
const oldCwd=process.cwd();process.chdir(dir);
const wire=[],handles=[],finals=[],cases=[];
let arm="broad",requests=0;
const marker="NEEDLE-UNIQUE-EXACT-XY789",target="focus.txt";
const callsFor=mode=>[
 {name:"read",input:{file_path:path.join(dir,"fixture",target),offset:mode==="broad"?1:8,limit:mode==="broad"?400:1}},
 {name:"grep",input:{pattern:mode==="broad"?"row":marker,path:path.join(dir,"fixture",target)}},
 {name:"glob",input:{pattern:mode==="broad"?"**/*.txt":target,path:path.join(dir,"fixture")}}
];
globalThis.fetch=async(url,init)=>{
 assert.equal(new URL(url).hostname,"lodecut-fixture.invalid");
 const body=JSON.parse(init.body);wire.push(body);requests++;
 const first=requests%2===1;
 const frames=[{type:"message_start",message:{id:"msg_fixture_"+requests,type:"message",role:"assistant",model:"deepseek-flash",content:[],stop_reason:null,stop_sequence:null,usage:{input_tokens:1,output_tokens:0}}}];
 if(first)for(const [index,c] of callsFor(arm).entries()){
  frames.push({type:"content_block_start",index,content_block:{type:"tool_use",id:"toolu_"+arm+"_"+index,name:c.name,input:{}}},
    {type:"content_block_delta",index,delta:{type:"input_json_delta",partial_json:JSON.stringify(c.input)}},{type:"content_block_stop",index});
 }else frames.push({type:"content_block_start",index:0,content_block:{type:"text",text:""}},{type:"content_block_delta",index:0,delta:{type:"text_delta",text:"fixture complete"}},{type:"content_block_stop",index:0});
 frames.push({type:"message_delta",delta:{stop_reason:first?"tool_use":"end_turn",stop_sequence:null},usage:{output_tokens:1}},{type:"message_stop"});
 return new Response(frames.map(x=>"event: "+x.type+"\ndata: "+JSON.stringify(x)+"\n\n").join(""),{status:200,headers:{"content-type":"text/event-stream"}});
};
const imp=n=>import(pathToFileURL(path.join(sdk,n,"lib/index.js")));
const {Context}=await imp("cordis");const root=new Context();
const load=async(n,c)=>{const mod=await imp(n);await root.plugin(mod.default??mod,c);};
const run=args=>spawnSync(exe,args,{cwd:dir,encoding:"utf8",timeout:12000});
const textOf=r=>r.content.length===1&&r.content[0].type==="text"?r.content[0].text:null;
let receipt;
try{
 await fs.mkdir(path.join(dir,"fixture"));
 const lines=Array.from({length:400},(_,i)=>"record row "+String(i+1).padStart(4,"0")+" : ordinary engineering inventory evidence "+(i===7?marker:"not selected"));
 await fs.writeFile(path.join(dir,"fixture",target),lines.join("\n")+"\n");
 for(let i=0;i<30;i++)await fs.writeFile(path.join(dir,"fixture","other-"+i+".txt"),"other small file\n");
 await load("cordis-plugin-loader",{baseUrl:pathToFileURL(path.join(dir,"fixture.mjs")).href});
 await load("dsh-session-persistence-jsonl",{root:path.join(dir,"sessions"),compression:"none"});
 await load("dsh-session-data-persisted");await load("dsh-session-projection");await load("dsh-session-store");await load("dsh-agent");
 await load("dsh-fs-local");await load("dsh-working-directory");await load("dsh-system-prompt");await load("dsh-commands");
 await load("dsh-tools");await load("dsh-tool-registry-native");await load("dsh-subprocess-local");
 await load("dsh-pwsh-local",{maxOutputBytes:16000});await load("dsh-shell-env");await load("dsh-tool-pwsh",{enableRunInBackground:false,promoteOnTimeout:false});
 await load("dsh-tool-fs",{read:true,readImage:false,write:true,edit:true});
 await load("dsh-tool-fs-search",{sampleOverCapGlobResults:false});
 await load("dsh-llm");const llm=await imp("dsh-llm"),ds=await imp("dsh-llm-deepseek");
 const options=ds.resolveAdapterOptions({baseURL:"https://lodecut-fixture.invalid/anthropic",maxTokens:128,streamIdleTimeoutMs:5000});
 const adapter=new ds.DeepSeekAdapter({options:()=>options,resolveAuth:async()=>({headers:{},credentialHeaders:{}}),resolveUserId:()=>"synthetic-fixture",resolveFiles:()=>new ds.DeepSeekFileStore({index:new ds.DeepSeekUploadIndex(path.join(dir,"files.json")),fetch:globalThis.fetch}),prepareExtensions:async()=>({fields:{},accept:async()=>{}})});
 root.llm.registerAdapter(["deepseek-official"],adapter);await load("dsh-agent-loop",{maxParallelToolCalls:3});
 const out=path.join(dir,"overlay"),prep=run(["setup","dsh","prepare",out]);assert.equal(prep.status,0,prep.stderr);
 assert.ok((await fs.readFile(path.join(out,"lodecut-dsh-observe.patch.yml"),"utf8")).includes("observeOnly: true"));
 const copiedRTK=path.join(dir,"rtk.exe");await fs.copyFile(rtk,copiedRTK);
 const rtkEntry=await root.loader.create({id:"dsh-rtk-workbench",name:pathToFileURL(workbench).href,config:{rtkPath:copiedRTK,pipelineMode:"plugin-owned",rewriteEnabled:false,denyEnabled:false,compressEnabled:true,compressFileTools:false,statsPersist:"aggregate",awarenessEnabled:false,annotateRewrites:false}});
 await root.loader.await();assert.ok(root.loader.resolve(rtkEntry).fiber,"actual Workbench not loaded");
 const nativeEntry=await root.loader.create({id:"lodecut-native",name:pathToFileURL(path.join(out,"lodecut-dsh.mjs")).href,config:{enabled:true,observeOnly:true,observeFileTools:true,executable:exe}});
 await root.loader.await();assert.ok(root.loader.resolve(nativeEntry).fiber);
 root.on("tools/result",(exec,result)=>{finals.push({tool:exec.name,id:String(exec.callId),session:String(exec.agent?.session?.id??""),result});});
 for(const name of ["broad","narrow"]){
  arm=name;const h=await root.agents.create({sessionId:"native-context-"+name,meta:{cwd:dir},agentOptions:{provider:"deepseek-official",model:"deepseek-flash"},setup:ctx=>{ctx.tools.restrict({allow:["read","grep","glob"]});}});
  handles.push(h);const agent=h.agent;const before=wire.length,begin=finals.length,t=Date.now();
  agent.followup(llm.createUserMessage({source:{kind:"user"},content:[{type:"text",text:"Find the exact unique marker on line 8, its search match, and the exact filename."}]}));
  const end=Date.now()+20000;for(;;){
   if(agent.session.snapshotEvents().some(e=>e.type==="turn/end"))break;
   if(Date.now()>end)throw Error("native agent turn timeout");await new Promise(r=>setTimeout(r,40));
  }
  assert.equal(wire.length,before+2);
  const result=finals.slice(begin);assert.equal(result.length,3,result.map(x=>x.tool));
  const r=Object.fromEntries(result.map(x=>[x.tool,x.result]));
  for(const x of Object.values(r))assert.equal(x.isError,false);
  assert.ok(r.read.value.lines.some(x=>x.number===8&&x.text.includes(marker)));
  assert.ok(r.grep.value.matches.some(x=>x.lineNumber===8&&x.line.includes(marker)));
  assert.ok(r.glob.value.paths.some(x=>x.endsWith(target)));
  // Final frozen native text must contain the exact facts the fixture model sees.
  assert.ok(textOf(r.read).includes(marker));assert.ok(textOf(r.grep).includes(marker));assert.ok(textOf(r.glob).includes(target));
  const second=JSON.stringify(wire[before+1].messages);
  assert.ok(second.includes(marker)&&second.includes(target));
  const bytesByTool=Object.fromEntries(Object.entries(r).map(([k,v])=>[k,Buffer.byteLength(textOf(v),"utf8")]));
  const command=await root.commands.execute(agent,"/rtk stats --json",[],new AbortController().signal);
  assert.equal(command?.result?.kind,"success","actual Workbench stats command unavailable");
  const s=JSON.parse(command.result.text);
  assert.equal(s.compress.calls,0,"unexpected file/search compression");
  cases.push({name,workbench_scope_skips:s.skipped.scope??0,workbench_skipped:s.skipped,visible_text_bytes:bytesByTool,total_visible_bytes:Object.values(bytesByTool).reduce((a,b)=>a+b,0),wire_requests:2,wire_serialized_bytes:wire.slice(before,before+2).map(w=>Buffer.byteLength(JSON.stringify(w))),schema_bytes:Buffer.byteLength(JSON.stringify(wire[before].tools)),exact:true,elapsed_ms:Date.now()-t});
 }
 // Actual native failure, observation must not alter tool response or count it as a saved text result.
 const bad=await root.tools.execute({agent:handles[0].agent,calls:[{type:"tool-call",id:"bad-read",name:"read",arguments:JSON.stringify({file_path:path.join(dir,"fixture","missing.txt")})}],signal:new AbortController().signal});
 assert.equal(bad.results[0].result.isError,true);
 await new Promise(r=>setTimeout(r,300));
 const metrics=run(["savings","--app","dsh","--opportunities"]);assert.equal(metrics.status,0,metrics.stderr);
 const opportunityLines=metrics.stdout.split(/\r?\n/).filter(x=>/^dsh\s/.test(x));assert.ok(opportunityLines.length>=3,metrics.stdout);
 const parsed=Object.fromEntries(opportunityLines.map(l=>{const a=l.trim().split(/\s+/);return[a[1],a.slice(2).map(Number)]}));
 for(const tool of ["read","grep","glob"]){
  const row=parsed["dsh_"+tool+"_context"];assert.ok(row,metrics.stdout);
  assert.equal(row[0],2);assert.equal(row[1],2);
  const expected=cases.reduce((a,c)=>a+c.visible_text_bytes[tool],0);
  assert.equal(row[3],expected);assert.equal(row[4],expected);
 }
 // Privacy: inspect only our disposable numeric ledger, validate no raw text.
 const state=path.join(dir,"state");let rows=0;
 async function checkFiles(at){for(const entry of await fs.readdir(at,{withFileTypes:true})){
  const p=path.join(at,entry.name);if(entry.isDirectory())await checkFiles(p);else if(entry.name.endsWith(".jsonl")){
   const data=await fs.readFile(p,"utf8");assert.ok(!data.includes(marker)&&!data.includes(target));
   for(const l of data.split(/\r?\n/).filter(Boolean)){const record=JSON.parse(l);if(record.app==="dsh")rows++;}
  }
 }}
 await checkFiles(state);assert.ok(rows>=6);
 const priorNarrow=finals.filter(x=>x.session==="native-context-narrow").map(x=>[x.tool,textOf(x.result)]).sort();
 assert.equal(priorNarrow.length,3);
 // Same exact native narrow task with observer disabled, Workbench untouched.
 await root.loader.update(nativeEntry,{disabled:true});await root.loader.await();
 arm="narrow";
 const ctl=await root.agents.create({sessionId:"native-context-stock-control",meta:{cwd:dir},agentOptions:{provider:"deepseek-official",model:"deepseek-flash"},setup:ctx=>{ctx.tools.restrict({allow:["read","grep","glob"]});}});
 handles.push(ctl);const w0=wire.length,f0=finals.length,t0=Date.now();
 ctl.agent.followup(llm.createUserMessage({source:{kind:"user"},content:[{type:"text",text:"Find the exact unique marker on line 8, its search match, and the exact filename."}]}));
 const until=Date.now()+20000;for(;;){if(ctl.agent.session.snapshotEvents().some(e=>e.type==="turn/end"))break;if(Date.now()>until)throw Error("stock control timeout");await new Promise(r=>setTimeout(r,40));}
 assert.equal(wire.length,w0+2);
 const control=finals.slice(f0).map(x=>[x.tool,textOf(x.result)]).sort();assert.deepEqual(control,priorNarrow);
 const observedControlMs=Date.now()-t0;
 const ctlMetrics=run(["savings","--app","dsh","--opportunities"]);assert.equal(ctlMetrics.status,0);assert.equal(ctlMetrics.stdout,metrics.stdout,"disabled observer mutated receipt totals");
 const observer_control={exact_native_text_equality:true,narrow_observer_elapsed_ms:cases[1].elapsed_ms,narrow_observer_off_elapsed_ms:observedControlMs,wire_request_bytes:wire.slice(w0,w0+2).map(x=>Buffer.byteLength(JSON.stringify(x))),no_new_receipt:true};

 receipt={scope:"actual installed DSH native AgentLoop and read/grep/glob, installed RTK Workbench with disposable binary/home + Lodecut observe-only; fixture transport",provider_live:false,cases,observer_control,metrics:parsed,ledger_rows:rows,no_source_text:true,failed_read_raw:true};
}catch(e){
 console.error("native fixture primary error:",e?.message??String(e));
 throw e;
}finally{
 for(const h of handles.reverse())await h.dispose();
 await root.fiber.dispose();
 if(receipt){
  // Actual Workbench session store on disk, compare scope skip counts.
  const statsPath=path.join(dir,"rtk-workbench","stats.json");
  let persisted;
  try { persisted=JSON.parse(await fs.readFile(statsPath,"utf8")); }
  catch(e){if(e.code!=="ENOENT")throw e;}
  receipt.workbench_scope_skips=cases.reduce((a,s)=>a+s.workbench_scope_skips,0);
  receipt.workbench_compressions=0;
  receipt.skip_only_workbench_stats_persisted=!!persisted;
 }
 // Persist numeric result before cleanup; a cleanup failure stays a failure.
 if(receipt)await fs.writeFile(report,JSON.stringify(receipt,null,2)+"\n");
 process.chdir(oldCwd);
 try { await fs.rm(dir,{recursive:true,force:true,maxRetries:2,retryDelay:500}); }
 catch(e){console.error("fixture cleanup error:",e.code);if(receipt)throw e;}

}
assert.ok(receipt);await fs.writeFile(report,JSON.stringify(receipt,null,2)+"\n");console.log(JSON.stringify(receipt));
