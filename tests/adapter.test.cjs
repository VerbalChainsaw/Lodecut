const test = require('node:test');
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {join} = require('node:path');
const rewrite = require('../src/pre.cjs');
const compact = require('../src/rtk.cjs');
const fixture = 'node --test failure.fixture.cjs';
const repeat = Buffer.from('example build message\n'.repeat(250)+'ERROR keep me\n');
// A nested node --test exits early under the parent test runner environment.
const {NODE_TEST_CONTEXT,...env} = process.env;
const ps = cmd=>spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',cmd],{env,cwd:__dirname,encoding:'utf8'});
test('single-command grammar and bypass',()=>{
  for (const c of ['git status','git log -20','npm test','pnpm run build',fixture,'python -m pytest -q','cargo test','go test ./...','dotnet build','npx tsc --noEmit','vitest run']) assert(rewrite(c),c);
  for(const c of ['git status --porcelain','git diff','git log --format=%s','git status | Out-String','npm test; echo hi','node --test --test-reporter=tap','python -m pytest --junitxml=x','npm test -- --token=abc','git status # raw','Get-Content x','rg x','git push','npm run publish','npm test > file','npm test && git status','npm test $env:X','node --test "a b"','pytest --collect-only','node --test foo.json','eslint -f checkstyle src','npm test --pwd=abc','npm test --access-key=abc','vitest','npm test\nwhoami','node --test --watch','git status --short','node --test api-key.pem']) assert(!rewrite(c),c);
  process.env.CODEX_RTK_DISABLE='1';
  try { assert(!rewrite('git status')); } finally {delete process.env.CODEX_RTK_DISABLE;}
});
test('input contract emits no rewrite on unrelated or malformed events',()=>{
  for(const input of ['{',JSON.stringify({hook_event_name:'PostToolUse',tool_name:'Bash',tool_input:{command:fixture}}),JSON.stringify({hook_event_name:'PreToolUse',tool_name:'apply_patch',tool_input:{command:fixture}})]) {
    const r=spawnSync(process.execPath,[join(__dirname,'../src/pre.cjs')],{input});
    assert.equal(r.status,0);assert.equal(r.stdout.length,0);
  }
});
test('PowerShell producer failures and success survive filtering',()=>{
  for(const [c,status] of [['missing-rtk-test-app.exe',1],['Write-Error oops',1],['node -e "process.exit(7)"',7],['node -e "process.exit(0)"',0]]) {
    const r=ps(rewrite('npm test').replace('npm test',c));
    assert.equal(r.status,status,c+': '+r.stdout+r.stderr);
  }
});
test('real tool to engine to exact recall',()=>{
  const r=ps(rewrite(fixture));
  assert.equal(r.status,1);assert.match(r.stdout,/UNIQUE_ERROR_462/);assert.match(r.stdout,/\[x250\]/);
  const hash=r.stdout.match(/rtk recall ([a-f0-9]+)/)[1];
  const restored=spawnSync(process.execPath,[join(__dirname,'../src/rtk.cjs'),'recall',hash,'--full'],{encoding:'utf8'});
  assert.equal(restored.status,0);assert.equal(restored.stdout.split('repeat identical build message').length-1,250);
  assert.match(restored.stdout,/UNIQUE_ERROR_462/);
});
test('small, binary, malformed, large, sensitive and structured data never reach engine',()=>{
  let calls=0;
  for(const b of [Buffer.from('ok'),Buffer.alloc(4096),Buffer.alloc(4096,255),Buffer.alloc(8388609,65),Buffer.from('Authorization: Bearer hidden\n'+repeat),Buffer.from(JSON.stringify({value:'x'.repeat(4096)}))]) assert.equal(compact(b,()=>calls++),b);
  assert.equal(calls,0);
});
test('engine failure, corrupted recall and lost diagnostic fail open',()=>{
  const output=s=>({status:0,stdout:JSON.stringify({hookSpecificOutput:{hookEventName:'PostToolUse',updatedToolOutput:{stdout:s+'\n[full output: rtk recall abcdef0123456789]'}}})});
  for(const fake of [()=>({status:1}),()=>({status:0,stdout:'{'}),(_e,args)=>args[0]==='hook'?output('ERROR keep me'):{status:0,stdout:Buffer.from('wrong')},(_e,args)=>args[0]==='hook'?output('too short'):{status:0,stdout:repeat}]) assert.equal(compact(repeat,fake),repeat);
});
test('oversize pipe passes all bytes through',()=>{
  const data=Buffer.alloc(9*1024*1024,97);
  const r=spawnSync(process.execPath,[join(__dirname,'../src/rtk.cjs'),'filter'],{input:data,maxBuffer:data.length+4096});
  assert.equal(r.status,0);assert(data.equals(r.stdout));
});
