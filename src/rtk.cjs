const {spawn,spawnSync} = require('node:child_process');
const {join} = require('node:path');
const exe = join(__dirname,'rtk.exe');
const [mode,...args] = process.argv.slice(2);
const write = data => process.stdout.write(data);
const limit = 8*1024*1024;
function compact(buf) {
  if(buf.length<2048 || buf.includes(0) || !require('node:buffer').isUtf8(buf)) return write(buf);
  const stdout = buf.toString();
  const input = JSON.stringify({hook_event_name:'PostToolUse',tool_name:'Bash',
    tool_input:{command:'codex-terminal'},tool_response:{stdout,stderr:'',interrupted:false}});
  try {
    const result = spawnSync(exe,['hook','claude'],{input,encoding:'utf8',timeout:5000,
      windowsHide:true,maxBuffer:limit*3,cwd:__dirname,env:{...process.env,RTK_CONFIG_DIR:__dirname}});
    if(result.status===0) {
      const hook = JSON.parse(result.stdout).hookSpecificOutput;
      const out = hook.updatedToolOutput;
      if(typeof out.stdout==='string' && out.stdout.trim() && !out.stderr) {
        const text = out.stdout+(hook.additionalContext?'\n'+hook.additionalContext:'')+'\n';
        if(Buffer.byteLength(text)<buf.length && /rtk recall [a-f0-9]{8,}/i.test(text)) return write(text);
      }
    }
  } catch {} // Keep original bytes on malformed or unavailable filter.
  write(buf);
}
let parts=[], size=0;
function collect(chunk) {
  size+=chunk.length;
  if(size<=limit) return parts.push(chunk);
  if(parts.length) {write(Buffer.concat(parts));parts=[];}
  write(chunk);
}
function finish(){if(size<=limit) compact(Buffer.concat(parts));}
if(mode==='filter') {
  process.stdin.on('data',collect).on('end',finish);
} else if(mode==='run' && args.length) {
  const child=spawn(args[0],args.slice(1),{windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.stdout.on('data',collect);
  child.stderr.on('data',collect);
  child.on('error',e=>{console.error(e.message);process.exitCode=127});
  child.on('close',code=>{process.exitCode??=code??1;finish()});
} else if(mode==='recall' || (mode==='git' && ['status','log','diff'].includes(args[0]))) {
  const result=spawnSync(exe,[mode,...args],{stdio:'inherit',windowsHide:true});
  if(result.error) console.error(result.error.message);
  process.exitCode=result.status??1;
} else {
  console.error('Use run <exe> [args], filter, git status|log|diff, or recall <hash> --full');
  process.exitCode=2;
}
