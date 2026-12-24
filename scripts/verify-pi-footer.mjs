import path from "node:path";
import {pathToFileURL} from "node:url";
import fs from "node:fs";
import os from "node:os";
import {spawnSync} from "node:child_process";
import assert from "node:assert/strict";
const [sdkRoot,exe0,mode]=process.argv.slice(2);
const exe=path.resolve(exe0);
const dir=fs.mkdtempSync(path.join(os.tmpdir(),"lodecut-pi-footer-"));
const home=path.join(dir,"home");
fs.mkdirSync(home);
process.env.HOME=home;
process.env.USERPROFILE=home;
process.env.APPDATA=path.join(home,"AppData","Roaming");
process.env.LOCALAPPDATA=path.join(home,"AppData","Local");
const scratch=path.join(dir,"scratch");fs.mkdirSync(scratch);
process.env.TEMP=scratch;process.env.TMP=scratch;process.env.TMPDIR=scratch;
assert.equal(path.resolve(os.homedir()),path.resolve(home));
const sdk=await import(pathToFileURL(path.join(sdkRoot,"dist/index.js")).href);
const {DefaultResourceLoader,SettingsManager,createBashTool,getAgentDir,InteractiveMode}=sdk;
const {ExtensionRunner}=await import(pathToFileURL(path.join(sdkRoot,"dist/core/extensions/runner.js")).href);
const {runToolCall}=await import(pathToFileURL(path.join(sdkRoot,"node_modules/@earendil-works/pi-agent-core/dist/agent-loop.js")).href);
const {FooterDataProvider}=await import(pathToFileURL(path.join(sdkRoot,"dist/core/footer-data-provider.js")).href);
const profile=path.join(dir,"pi");
const project=path.join(dir,"project");
fs.mkdirSync(profile);fs.mkdirSync(project);
process.env.PI_CODING_AGENT_DIR=profile;
process.env.LODECUT_STATE_DIR=path.join(dir,"state");
const run=(args)=>spawnSync(exe,args,{cwd:project,encoding:"utf8"});
const footer=new FooterDataProvider(project);
let renders=0;
// Execute the actual native InteractiveMode UI method and provider. Avoid
// initializing a visible TUI, a session, or any model. Native footer renderer
// reads getExtensionStatuses() and draws it; a render request is captured.
const target={footerDataProvider:footer,ui:{requestRender(){renders++}}};
const ui={setStatus:InteractiveMode.prototype.setExtensionStatus.bind(target)};
try{
 assert.equal(path.resolve(getAgentDir()),profile);
 const prep=run(["setup","install","pi"]);assert.equal(prep.status,0,prep.stderr);
 const installedRuntime=path.join(home,".lodecut",process.platform==="win32"?"lodecut.exe":"lodecut");
 assert.deepEqual(fs.readFileSync(installedRuntime),fs.readFileSync(exe),"native adapter escaped disposable home");
 const loader=new DefaultResourceLoader({cwd:project,agentDir:getAgentDir(),settingsManager:SettingsManager.inMemory(),noSkills:true,noPromptTemplates:true,noThemes:true,noContextFiles:true});
 await loader.reload();
 const loaded=loader.getExtensions();
 const ext=loaded.extensions.find(e=>path.resolve(e.path)===path.resolve(profile,"extensions","lodecut.ts")||path.resolve(e.resolvedPath)===path.resolve(profile,"extensions","lodecut.ts"));
 assert.ok(ext&&!loaded.errors.length);
 assert.ok(ext.handlers.get("tool_result")?.[0]&&ext.handlers.get("tool_execution_end")?.[0]);
 const total=()=>run(["savings","--app","pi"]).stdout.split("\n").find(l=>l.startsWith("TOTAL "));
 const text=Array.from({length:180},(_,i)=>"src/deep/component-"+Math.floor(i/30)+".go:"+i+": ordinary terminal inspection evidence").join("\n")+"\n";
 fs.writeFileSync(path.join(project,"fixture.log"),text);
 async function test(mode,id,command,hasUI=true,change="") {
  assert.equal(run(["display",mode]).status,0);
  let producer, view, candidate;
  const before=total(), priorStatus=footer.getExtensionStatuses().get("lodecut-last");
  const ctx={cwd:project,sessionManager:{getSessionId:()=>id},hasUI,ui};
  const receiver={extensions:[ext],createContext:()=>ctx,isSessionBeforeEvent:()=>false,emitError(e){throw Error(JSON.stringify(e))}};
  if(change)receiver.extensions.push({path:"controlled downstream extension",handlers:new Map([["tool_result",[e=>{
    candidate=e.content[0].text;
    if(change==="restore")return {content:producer.content,...(producer.structuredContent===undefined?{}:{structuredContent:producer.structuredContent})};
    return {content:[{type:"text",text:candidate+"\npost-processor changed content"}]};
  }]]])});
  const tool=createBashTool(project);
  const finalized=await runToolCall({type:"toolCall",name:"bash",id,arguments:{command}},{
    tools:[tool],context:{messages:[],tools:[tool]},assistantMessage:{role:"assistant"},
    afterToolCall:async r=>{
      producer=r.result;
      view=await ExtensionRunner.prototype.emitToolResult.call(receiver,{...producer,type:"tool_result",toolName:"bash",toolCallId:id,input:{command},isError:r.isError});
      return view;
    }
  });
  assert.ok(producer,"native tool did not execute");
  assert.equal(total(),before,"candidate credited before final native end");
  assert.equal(footer.getExtensionStatuses().get("lodecut-last"),priorStatus,"footer changed before final native end");
  await ExtensionRunner.prototype.emit.call(receiver,{type:"tool_execution_end",toolName:"bash",toolCallId:id,result:finalized.result,isError:finalized.isError});
  return {producer,view,final:finalized.result,candidate,status:footer.getExtensionStatuses().get("lodecut-last")};
 }
 if(mode==="--transport-only"){
  const warnings=[], priorWarn=console.warn;
  console.warn=(...args)=>warnings.push(args.map(String).join(" "));
  const absent=installedRuntime+".fixture-away";
  fs.renameSync(installedRuntime,absent);
  try{
   for(const id of ["missing-hook","missing-again"]){
    const result=await test("all",id,"cat fixture.log");
    assert.equal(result.final.content[0].text,result.producer.content[0].text);
    assert.equal(result.status,undefined);
   }
   assert.ok(warnings.length>0&&warnings.length===new Set(warnings).size);
   assert.ok(warnings.every(w=>/^Lodecut pi hook (unavailable|input failed) \(local reply unavailable; savings not confirmed\)$/.test(w)),warnings.join("\n"));
   assert.match(total(),/TOTAL\s+-\s+0\/0\/0 /);
   console.log(JSON.stringify({nativeMissingHook:true,rawPreserved:true,noFalseReceipt:true,warningCategories:warnings,modelNoticeAbsent:true}));
  }finally{fs.renameSync(absent,installedRuntime);console.warn=priorWarn;}
  assert.equal(run(["setup","remove","pi"]).status,0);
 }else{
 const a=await test("on","on","cat fixture.log");
 const raw=a.producer.content[0].text,shown=a.final.content[0].text;
 const diff=Buffer.byteLength(raw)-Buffer.byteLength(shown);
 assert.ok(diff>0);
 assert.ok(a.status.includes("Lodecut last | saved "+diff+" B"),a.status);
 assert.ok(a.status.includes("before retrieval, not billing"));
 assert.ok(!shown.includes("Lodecut last |"));
 const id=shown.match(/recall ([0-9a-f]{32}) --full/)?.[1];assert.ok(id);
 const recall=run(["--host","pi","recall",id,"--full"]);assert.equal(recall.status,0);assert.equal(recall.stdout,raw);
 const b=await test("all","raw","echo native-raw");
 assert.equal(b.view,undefined);assert.ok(b.status.includes("unmeasured"));
 const c=await test("off","off","cat fixture.log");
 assert.ok(c.view?.content?.[0]?.text);assert.equal(c.status,undefined);
 const before=renders;
 const d=await test("on","no-ui","cat fixture.log",false);
 assert.ok(d.view?.content?.[0]?.text);assert.equal(renders,before);
 assert.equal(d.status,undefined);
 const restored=await test("all","restored","cat fixture.log",true,"restore");
 assert.ok(Buffer.byteLength(restored.candidate)<Buffer.byteLength(restored.producer.content[0].text));
 assert.equal(restored.final.content[0].text,restored.producer.content[0].text);
 assert.match(restored.status,/unchanged .*0 saved/);
 const changed=await test("all","changed","cat fixture.log",true,"mutate");
 assert.ok(changed.final.content[0].text.endsWith("post-processor changed content"));
 assert.match(changed.status,/unmeasured/);
 const finalTotal=total();
 assert.match(finalTotal,/TOTAL\s+-\s+3\/1\/2\s+0\s+1 /);
 const fields=finalTotal.trim().split(/\s+/);
 assert.equal(Number(fields[8]),Number(fields[5])-Number(fields[6])-Number(fields[7]));
 assert.ok(Number(fields[7])>Buffer.byteLength(raw),"full recall cost must include arguments");
 assert.equal(run(["setup","remove","pi"]).status,0);
 console.log(JSON.stringify({nativeLoader:true,nativeShell:true,nativeCoreToolCall:true,nativeChain:true,restoredFinalBytes:Buffer.byteLength(restored.final.content[0].text),restoredFooter:restored.status,changedFooter:changed.status,finalTotal,actualFooterProvider:true,actualInteractiveMethod:true,renderRequests:renders,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),displayOn:a.status,displayAllRaw:b.status,offCleared:true,headlessNoUI:true,exactRecall:true,modelNoticeAbsent:true}));
 }
} finally {footer.dispose();fs.rmSync(dir,{recursive:true,force:true})}
