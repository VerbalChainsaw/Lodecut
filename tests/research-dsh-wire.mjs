import assert from "node:assert/strict";
import fs from "node:fs/promises";
import {join,resolve} from "node:path";
import {tmpdir} from "node:os";
import {pathToFileURL} from "node:url";
const [base,report]=process.argv.slice(2);
if(!base||!report)throw Error("Usage: node tests/research-dsh-wire.mjs SDK_ROOT REPORT");
for(const k of Object.keys(process.env))if(/^(DEEPSEEK_|OPENAI_|ANTHROPIC_|GEMINI_|COPILOT_|DSH_HOME|LODECUT_|RTK_)/.test(k))delete process.env[k];
const temp=await fs.mkdtemp(join(tmpdir(),"lc-dsh-wire-"));
process.env.DSH_HOME=temp;
process.env.HTTP_PROXY="http://127.0.0.1:1";process.env.HTTPS_PROXY="http://127.0.0.1:1";
// Never call the original fetch. This exercises the installed serializer and
// request transport up to its outbound boundary, with a local in-process peer.
const captured=[];
globalThis.fetch=async(url,init)=>{
 const u=new URL(url);
 assert.equal(u.hostname,"lodecut-fixture.invalid");
 assert.equal(init.method,"POST");
 const body=JSON.parse(init.body);
 const headers=new Headers(init.headers);
 captured.push({body,bytes:Buffer.byteLength(init.body),beta:headers.get("anthropic-beta")});
 const frames=[
  {type:"message_start",message:{id:"msg_fixture",type:"message",role:"assistant",model:"deepseek-flash",content:[],stop_reason:null,stop_sequence:null,usage:{input_tokens:1,output_tokens:0}}},
  {type:"content_block_start",index:0,content_block:{type:"text",text:""}},
  {type:"content_block_delta",index:0,delta:{type:"text_delta",text:"fixture"}},
  {type:"content_block_stop",index:0},
  {type:"message_delta",delta:{stop_reason:"end_turn",stop_sequence:null},usage:{output_tokens:1}},
  {type:"message_stop"}
 ];
 return new Response(frames.map(x=>"event: "+x.type+"\ndata: "+JSON.stringify(x)+"\n\n").join(""),{status:200,headers:{"content-type":"text/event-stream"}});
};
try{
 const imp=async n=>import(pathToFileURL(join(resolve(base),n,"lib/index.js")).href);
 const llm=await imp("dsh-llm"), ds=await imp("dsh-llm-deepseek");
 const config=ds.resolveAdapterOptions({baseURL:"https://lodecut-fixture.invalid/anthropic",maxTokens:128,streamIdleTimeoutMs:5000});
 const adapter=new ds.DeepSeekAdapter({
  options:()=>config,resolveAuth:async()=>({headers:{},credentialHeaders:{}}),
  resolveUserId:()=>"synthetic-fixture",
  resolveFiles:()=>new ds.DeepSeekFileStore({index:new ds.DeepSeekUploadIndex(join(temp,"files.json")),fetch:globalThis.fetch}),
  prepareExtensions:async()=>({fields:{},accept:async()=>{}})
 });
 const info=await adapter.resolveModel("deepseek-official","deepseek-flash");
 assert.equal(info.id,"deepseek-flash");assert.equal(info.toolUpdate,"addition-only");
 // Synthetic tool shapes; size/count ratio is an engineering model, not the actual user's catalog.
 const all=Array.from({length:222},(_,i)=>({name:i===0?"pwsh":"fixture_tool_"+String(i).padStart(3,"0"),
  description:"Synthetic bounded tool fixture "+i+" "+("Describe correct input and output, retain exact evidence. ".repeat(16)),
  parameters:{type:"object",properties:{query:{type:"string",description:"Literal selector"},limit:{type:"integer"}},required:["query"],additionalProperties:false}}));
 const slim=all.slice(0,12);
 const declared=all.map((t,i)=>i<12?t:{...t,deferLoading:true});
 const last=all[200];
 const user={role:"user",content:[{type:"text",text:"synthetic fixture request"}]};
 const nextUser={role:"user",content:[{type:"text",text:"use newly available fixture"}]};
 const change={role:"developer",id:"fixture-addition",content:[{type:"tool-addition",toolName:last.name}]};
 const tests=[
  ["full",llm.projectToolUpdates([user],all,info.toolUpdate,{tools:all,updates:[]}),222,0],
  ["fixed-slim",llm.projectToolUpdates([user],slim,info.toolUpdate,{tools:slim,updates:[]}),12,0],
  ["deferred-catalog",llm.projectToolUpdates([user],declared,info.toolUpdate,{tools:declared,updates:[]}),222,210],
  ["add-one",llm.projectToolUpdates([user,change,nextUser],[...slim,last],info.toolUpdate,{tools:declared,updates:[{messageId:change.id,additions:[last]}]}),222,210],
  ["unsupported-route",llm.projectToolUpdates([user],declared,undefined,{tools:declared,updates:[]}),222,0]
 ];
 const receipts=[];
 for(const [name,projected,count,deferred] of tests){
  const before=captured.length;
  const chunks=[];
  for await(const chunk of adapter.stream({provider:"deepseek-official",model:"deepseek-flash",messages:projected.messages,tools:projected.tools,maxTokens:32}))chunks.push(chunk);
  assert.equal(captured.length,before+1);
  assert.ok(chunks.length>0,"mock stream must be processed");
  const c=captured.at(-1),ts=c.body.tools;
  assert.equal(ts.length,count);
  assert.equal(ts.filter(t=>t.defer_loading===true).length,deferred);
  const updates=c.body.messages.flatMap(m=>m.content).filter(b=>b.type==="tool_addition");
  assert.equal(updates.length,name==="add-one"?1:0);
  if(name==="add-one")assert.equal(updates[0].tool.name,last.name);
  receipts.push({name,wire_tools:ts.length,marked_deferred:deferred,initial_immediate_tools:count-deferred,
    additions:updates.length,tool_schema_wire_bytes:Buffer.byteLength(JSON.stringify(ts)),request_body_bytes:c.bytes,
    mock_stream_received:true,tool_change_beta_present:!!c.beta});
 }
 // Ensure the first request and the new activation use the same declared catalog.
 assert.deepEqual(captured[2].body.tools,captured[3].body.tools);
 await fs.writeFile(report,JSON.stringify({sdk:JSON.parse(await fs.readFile(join(resolve(base),"dsh-llm","package.json"),"utf8")).version,
  builtin_flash_tool_update:info.toolUpdate,transport:"installed Messages adapter, in-process mocked fetch, no external network",
  actual_account_route:false,synthetic_catalog:true,cases:receipts},null,2)+"\n");
 console.log(JSON.stringify(receipts));
}finally{await fs.rm(temp,{recursive:true,force:true});}
