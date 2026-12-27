import {pathToFileURL} from "node:url";
import path from "node:path";
import fs from "node:fs/promises";
import os from "node:os";
import {spawnSync} from "node:child_process";
import assert from "node:assert/strict";
const [base,exe0]=process.argv.slice(2);
if(!base||!exe0)throw Error("Use: node scripts/verify-dsh-native.mjs ABSOLUTE_DSH_PACKAGE_ROOT LODECUT_BINARY");
// This proof uses no model or network service. Strip provider credentials
// from this disposable process and restrict accidental external HTTP routes.
for(const key of Object.keys(process.env)) if(/^(DEEPSEEK_|OPENAI_|ANTHROPIC_|GEMINI_|COPILOT_|DSH_HOME|LODECUT_|RTK_)/.test(key))delete process.env[key];
process.env.HTTP_PROXY="http://127.0.0.1:1";
process.env.HTTPS_PROXY="http://127.0.0.1:1";
const exe=path.resolve(exe0);
const imp=n=>import(pathToFileURL(path.join(base,n,"lib/index.js")));
const {Context}=await imp("cordis");
const root=new Context();
const dir=await fs.mkdtemp(path.join(os.tmpdir(),"dsh-lodecut-native-"));
process.env.LODECUT_STATE_DIR=path.join(dir,"state");
const load=async(n,c)=>{const mod=await imp(n);await root.plugin(mod.default??mod,c);}
const run=(args)=>spawnSync(exe,args,{cwd:dir,encoding:"utf8"});
const fixture=Array.from({length:180},(_,i)=>"src/deep/component-"+Math.floor(i/30)+".go:"+i+": ordinary terminal inspection evidence").join("\n")+"\n";
try {
 await load("cordis-plugin-loader",{baseUrl:pathToFileURL(path.join(dir,"fixture.mjs")).href});
 await load("dsh-session-persistence-jsonl",{root:path.join(dir,"sessions"),compression:"none"});
 await load("dsh-session-data-persisted");
 await load("dsh-session-projection");
 await load("dsh-fs-local");
 await load("dsh-working-directory");
 await load("dsh-system-prompt");
 await load("dsh-tools");
 await load("dsh-tool-registry-native");
 await load("dsh-subprocess-local");
 await load("dsh-pwsh-local",{maxOutputBytes:16000});
 await load("dsh-shell-env");
 await load("dsh-tool-pwsh",{enableRunInBackground:false,promoteOnTimeout:false});
 const overlay=path.join(dir,"overlay");
 const prep=run(["setup","dsh","prepare",overlay]);assert.equal(prep.status,0,prep.stderr);
 const again=run(["setup","dsh","prepare",overlay]);assert.equal(again.status,0,again.stderr);
 const nativeEntry=await root.loader.create({id:"lodecut-native",name:pathToFileURL(path.join(overlay,"lodecut-dsh.mjs")).href,config:{enabled:true,executable:exe}});
 await root.loader.await();
 assert.ok(root.loader.resolve(nativeEntry).fiber);
 await fs.writeFile(path.join(dir,"fixture.log"),fixture);
 await fs.writeFile(path.join(dir,"clipped.log"),fixture.repeat(10));
 const observed=[];
 root.on("tools/result",(exec,result)=>{observed.push({call:String(exec.callId),result});});
 const call=async(id,command)=>{
   const response=await root.tools.execute({calls:[{type:"tool-call",id,name:"pwsh",arguments:JSON.stringify({command,description:"Inspect local fixture",workdir:dir})}],signal:new AbortController().signal});
   const r=response.results[0].result;
   assert.deepEqual(observed.at(-1).result,r); // finalized event equals actual native batch handoff
   return r;
 };
 if(process.env.DSH_PROOF_NO_LF==="1"){
   const noLF=fixture.trimEnd();
   await fs.writeFile(path.join(dir,"no-final-newline.log"),noLF);
   const cmd="[Console]::Write([IO.File]::ReadAllText('no-final-newline.log'))";
   const r=await call("native-no-final-lf",cmd);
   const raw=r.value.stdout.text, shown=r.content[0].text;
   assert.equal(raw,noLF);assert.equal(r.value.exitCode,0);
   if(shown===raw){
     console.log(JSON.stringify({nativeLoader:true,nativeTool:true,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),exact:true,finalLF:false,compressed:false}));
     process.exitCode=3;
   }else{
     const id=shown.match(/recall ([0-9a-f]{32}) --full/)?.[1];assert.ok(id);
     const full=run(["--host","dsh","recall",id,"--full"]);assert.equal(full.status,0,full.stderr);assert.equal(full.stdout,raw);
     const opt=await call("native-no-final-lf-raw",cmd+" # raw");assert.equal(opt.content[0].text,opt.value.stdout.text);
     const failed=await call("native-no-final-lf-failed",cmd+"; exit 7");assert.equal(failed.value.exitCode,7);assert.ok(failed.content[0].text.includes(raw));
     console.log(JSON.stringify({nativeLoader:true,nativeTool:true,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),exact:full.stdout===raw,finalLF:false,compressed:true,rawOptOut:true,failureExit:7}));
   }
 } else if(process.env.DSH_PROOF_COMPOUND==="1"){
   const lines=Array.from({length:145},(_,i)=>i===70?"warning: inspect this component manually":`inspected project component ${String(i).padStart(4,"0")} within the current development inventory`);
   await fs.writeFile(path.join(dir,"compound.log"),lines.join("\n")+"\n");
   const cmd="Get-Content compound.log; Write-Output 'inspection complete'";
   const result=await call("compound-inspection",cmd);
   const raw=result.value.stdout.text,shown=result.content[0].text;
   assert.equal(result.value.exitCode,0);assert.equal(result.value.stdout.truncated,false);assert.equal(result.value.stderr.text,"");
   assert.ok(raw.includes("warning: inspect this component manually"));assert.ok(raw.includes("inspection complete"));
   if(process.env.DSH_PROOF_COMPOUND_EXPECT_RAW==="1"){
     assert.equal(shown,raw); await new Promise(r=>setTimeout(r,1000));
     console.log(JSON.stringify({nativeLoader:true,nativeTool:true,finalFrozenHandoff:true,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),baseline:true}));
   } else {
     assert.ok(shown.includes("omitted lines"));assert.ok(shown.includes("warning: inspect this component manually"));assert.ok(shown.includes("component 0069"));assert.ok(shown.includes("component 0071"));assert.ok(shown.includes("inspection complete"));
     assert.ok(Buffer.byteLength(shown)<Buffer.byteLength(raw)/2);
     const id=shown.match(/recall ([0-9a-f]{32}) --full/)?.[1];assert.ok(id);
     const query=["--host","dsh","recall",id,"--grep","component 0087"];
     const selective=run(query);assert.equal(selective.status,0,selective.stderr);assert.ok(selective.stdout.includes("component 0087"));
     await new Promise(r=>setTimeout(r,1000));
     const savings=run(["savings","--app","dsh"]);assert.equal(savings.status,0,savings.stderr);
     const total=savings.stdout.split(/\r?\n/).find(l=>l.startsWith("TOTAL "));assert.ok(total);
     const full=run(["--host","dsh","recall",id,"--full"]);assert.equal(full.status,0,full.stderr);assert.equal(full.stdout,raw);
     const rawControl=await call("compound-raw",cmd+" # raw");assert.equal(rawControl.content[0].text,rawControl.value.stdout.text);
     const failed=await call("compound-failed","Get-Content compound.log; exit 7");assert.equal(failed.value.exitCode,7);assert.ok(failed.content[0].text.includes(failed.value.stdout.text));
     console.log(JSON.stringify({nativeLoader:true,nativeTool:true,finalFrozenHandoff:true,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),selectiveBytes:Buffer.byteLength(selective.stdout),exactFullRecovery:full.stdout===raw,rawOptOut:true,failedExit:7,savingsBeforeFullRecovery:total}));
   }
 } else {
 const rawCommand="Get-Content fixture.log";
 const compressed=await call("native-success",rawCommand);
 const raw=compressed.value.stdout.text, shown=compressed.content[0].text;
 assert.equal(compressed.value.exitCode,0);
 assert.equal(compressed.value.stdout.truncated,false);
 assert.ok(Buffer.byteLength(shown)<Buffer.byteLength(raw),JSON.stringify({raw:Buffer.byteLength(raw),shown:Buffer.byteLength(shown),tail:shown.slice(-200)}));
 const id=shown.match(/recall ([0-9a-f]{32}) --full/)?.[1];assert.ok(id,"exact recall missing");
 const selective=process.env.DSH_PROOF_SELECTIVE==="1";
 const full=run(selective?["--host","dsh","recall",id,"--find","component-3.go:95: ordinary terminal inspection evidence"]:["--host","dsh","recall",id,"--full"]);assert.equal(full.status,0,full.stderr);
 if(selective)assert.ok(full.stdout.includes("src/deep/component-3.go:95: ordinary terminal inspection evidence"));else assert.equal(full.stdout,raw);
 const failure=await call("native-failure","Get-Content fixture.log; exit 7");
 assert.equal(failure.value.exitCode,7);assert.ok(failure.content[0].text.includes("[exit code: 7]"));assert.ok(failure.content[0].text.includes(failure.value.stdout.text));
 const clipped=await call("native-clipped","Get-Content clipped.log");
 assert.equal(clipped.value.stdout.truncated,true);assert.ok(clipped.content[0].text.includes("[output truncated; full output:"));assert.ok(!clipped.content[0].text.includes("recall "));
 const machine=await call("native-machine","Write-Output '{\"identity\":\"native-machine\"}'");
 assert.equal(machine.content[0].text,machine.value.stdout.text);
 const disabled=await call("native-raw","Get-Content fixture.log # raw");
 assert.equal(disabled.content[0].text,disabled.value.stdout.text);
 // The real Loader observes any enabled Workbench entry; the dummy is
 // deliberately inert, never loads the existing active user's plugin.
 const other=path.join(dir,"dsh-rtk-workbench.mjs");await fs.writeFile(other,"export function apply(){}");
 const otherID=await root.loader.create({id:"dsh-rtk-workbench",name:other});
 await root.loader.await();
 const conflict=await call("native-conflict",rawCommand);
 assert.equal(conflict.content[0].text,conflict.value.stdout.text);
 await root.loader.update(otherID,{disabled:true});await root.loader.await();
 const unblocked=await call("native-unblocked",rawCommand);
 assert.ok(Buffer.byteLength(unblocked.content[0].text)<Buffer.byteLength(unblocked.value.stdout.text));
 // Result observations are asynchronous and bounded, never delay native tool.
 await new Promise(r=>setTimeout(r,1000));
 const saving=run(["savings"]);assert.equal(saving.status,0,saving.stderr);
 console.log(JSON.stringify({nativeLoader:true,nativeTool:true,finalFrozenHandoff:true,rawBytes:Buffer.byteLength(raw),viewBytes:Buffer.byteLength(shown),recoveredExact:!selective&&full.stdout===raw,selectiveExact:selective,recallBytes:Buffer.byteLength(full.stdout),exit:compressed.value.exitCode,failureExit:failure.value.exitCode,clippedRaw:true,machineRaw:true,optOutRaw:true,conflictRaw:true,disabledConflictCompressed:true}));
 console.log(saving.stdout.split("\n").filter(l=>l.startsWith("dsh ")||l.startsWith("TOTAL ")).join("\n"));
 }
} finally {await root.fiber.dispose();await fs.rm(dir,{recursive:true,force:true,maxRetries:5,retryDelay:200})}
