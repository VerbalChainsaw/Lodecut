'use strict';
const {spawn, spawnSync} = require('node:child_process');
const {join} = require('node:path');
const {isUtf8} = require('node:buffer');
const exe = join(__dirname,'rtk.exe');
const limit = 8*1024*1024;
const options = {
  timeout:5000, windowsHide:true, maxBuffer:limit*3, cwd:__dirname,
  env:{...process.env, RTK_CONFIG_DIR:__dirname}
};

// Never submit recognizable credentials to the local recall store. This is a
// backstop, not a redaction service. Use # raw for confidential diagnostics.
const sensitive = /-----BEGIN [\w ]*PRIVATE KEY-----|(?:authorization|cookie|password|passwd|secret|access[_-]?key|api[_-]?key|token)\s*["']?\s*[:=]|(?:gh[pousr]_|github_pat_|sk-|Bearer )[a-zA-Z0-9_-]{16,}/i;
function compact(buf, run=spawnSync) {
  if(buf.length<2048 || buf.length>limit || buf.includes(0) || !isUtf8(buf)) return buf;
  const stdout=buf.toString();
  if(sensitive.test(stdout) || /^\s*[\[{]/.test(stdout) && looksStructured(stdout)) return buf;
  const input=JSON.stringify({hook_event_name:'PostToolUse',tool_name:'Bash',
    tool_input:{command:'codex-terminal'},tool_response:{stdout,stderr:'',interrupted:false}});
  try {
    const result=run(exe,['hook','claude'],{...options,input,encoding:'utf8'});
    if(result.status!==0) return buf;
    const hook=JSON.parse(result.stdout).hookSpecificOutput;
    const out=hook.updatedToolOutput;
    if(hook.hookEventName!=='PostToolUse' || typeof out.stdout!=='string' || !out.stdout.trim() || out.stderr || out.interrupted) return buf;
    const text=out.stdout+(hook.additionalContext?'\n'+hook.additionalContext:'')+'\n';
    const hint=text.match(/\[full output: rtk recall ([a-f0-9]{16,64})\]\s*$/);
    if(!hint || Buffer.byteLength(text)>=buf.length) return buf;
    // Protect distinct failures against the engine's long-output cap.
    const kept=new Set(text.split('\n').map(line=>line.trim()));
    for(const line of stdout.split('\n')) {
      if(/\b(?:failed|failure|error|fatal|panic|exception|assertionerror)\b/i.test(line) && !kept.has(line.trim())) return buf;
    }
    const original=run(exe,['recall',hint[1],'--full'],options);
    if(original.status!==0 || !buf.equals(original.stdout)) return buf;
    return Buffer.from(text);
  } catch { return buf; }
}
function looksStructured(s) {
  try { JSON.parse(s); return true; }
  catch { return /^\s*\{.*\}\s*\n\s*\{/.test(s); }
}
function stream(sources) {
  let parts=[], size=0;
  function write(data) {
    if(!process.stdout.write(data)) {
      for(const s of sources) s.pause();
      process.stdout.once('drain',()=>{for(const s of sources) s.resume();});
    }
  }
  for(const source of sources) source.on('data',chunk=>{
    size+=chunk.length;
    if(size<=limit) return parts.push(chunk);
    if(parts.length) {chunk=Buffer.concat([...parts,chunk]); parts=[];}
    write(chunk);
  });
  return ()=>{if(size<=limit) write(compact(Buffer.concat(parts)));};
}
if(require.main===module) {
  const [mode,...args]=process.argv.slice(2);
  if(mode==='filter') {
    process.stdin.on('end',stream([process.stdin]));
  } else if(mode==='run' && args.length) {
    const child=spawn(args[0],args.slice(1),{windowsHide:true,stdio:['ignore','pipe','pipe']});
    const finish=stream([child.stdout,child.stderr]);
    child.on('error',e=>{console.error(e.message);process.exitCode=127;});
    child.on('close',code=>{process.exitCode??=code??1;finish();});
  } else if(mode==='recall' || (mode==='git' && ['status','log','diff'].includes(args[0]))) {
    const result=spawnSync(exe,[mode,...args],{stdio:'inherit',windowsHide:true});
    if(result.error) console.error(result.error.message);
    process.exitCode=result.status??1;
  } else {
    console.error('Use run <exe> [args], filter, git status|log|diff, or recall <hash> --full');
    process.exitCode=2;
  }
}
module.exports=compact;
