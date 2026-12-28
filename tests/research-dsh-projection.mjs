import assert from "node:assert/strict";
import {readFileSync,writeFileSync} from "node:fs";
import {resolve,join} from "node:path";
import {pathToFileURL} from "node:url";
const [base,out]=process.argv.slice(2);
if(!base||!out) throw Error("Usage: node tests/research-dsh-projection.mjs SDK_ROOT REPORT");
for(const k of Object.keys(process.env)) if(/^(DEEPSEEK_|OPENAI_|ANTHROPIC_|DSH_HOME)/.test(k)) delete process.env[k];
process.env.HTTP_PROXY="http://127.0.0.1:1";process.env.HTTPS_PROXY="http://127.0.0.1:1";
const llm=await import(pathToFileURL(join(resolve(base),"dsh-llm","lib","index.js")).href);
const schema=name=>({name,description:"Synthetic bounded fixture "+name,parameters:{type:"object",properties:{q:{type:"string"}},required:["q"],additionalProperties:false}});
const pwsh=schema("pwsh"),late=schema("fixture_lookup"),other=schema("fixture_other");
const user={role:"user",content:[{type:"text",text:"fixture"}]};
const add={role:"developer",id:"fixture-update",content:[{type:"tool-addition",toolName:late.name}]};
const history={tools:[pwsh],updates:[{messageId:add.id,additions:[late]}]};
const projected=llm.projectToolUpdates([user,add],[pwsh,late],"addition-only",history);
assert.equal(projected.tools.length,2);assert.equal(projected.tools[0].name,pwsh.name);
assert.equal(projected.tools[1].deferLoading,true);assert.deepEqual(projected.messages,[user,add]);
// Unsupported route does not keep a deferred flag or suggest imaginary provider capability.
const noRoute=llm.projectToolUpdates([user,add],[pwsh,{...late,deferLoading:true}],undefined,history);
assert.equal(noRoute.tools[1].deferLoading,undefined);assert.deepEqual(noRoute.messages,[user]);
// Missing history is a distinct fallback, and cannot be represented as a proven activated update.
const missing=llm.projectToolUpdates([user],[pwsh,other],"addition-only",history);
assert.deepEqual(missing.tools,[pwsh,other]);assert.deepEqual(missing.messages,[user]);
const pkg=JSON.parse(readFileSync(join(resolve(base),"dsh-llm","package.json"),"utf8"));
writeFileSync(out,JSON.stringify({sdk:pkg.version,checks:["addition_deferred","history_update_preserved","unsupported_route_immediate","incomplete_history_current_list"],no_model_calls:true,fixture_only:true},null,2)+"\n");
console.log("PASS four native SDK projection assertions; provider support not tested");
