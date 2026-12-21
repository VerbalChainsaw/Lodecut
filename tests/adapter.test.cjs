const test = require('node:test');
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {join} = require('node:path');
const exe = join(__dirname,'../src/rtk-codex.exe');
const fs = require('node:fs');
const scratch=fs.mkdtempSync(join(require('node:os').tmpdir(),'rtk-tests-'));
process.env.CODEX_RTK_STATE_DIR=join(scratch,'state');
test.after(()=>fs.rmSync(scratch,{recursive:true,force:true}));
function rewrite(command, session_id){
  const input=JSON.stringify({hook_event_name:'PreToolUse',tool_name:'Bash',session_id,tool_input:{command}});
  const r=spawnSync(exe,[],{input,encoding:'utf8'});
  assert.equal(r.status,0);
  return r.stdout?JSON.parse(r.stdout).hookSpecificOutput.updatedInput.command:undefined;
}
const fixture = 'node --test failure.fixture.cjs';
// A nested node --test exits early under the parent test runner environment.
const {NODE_TEST_CONTEXT,...env} = process.env;
const ps = cmd=>spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',cmd],{env,cwd:__dirname,encoding:'utf8'});
test('single-command grammar and bypass',()=>{
  for (const c of ['git status','git log -20','npm test','pnpm run build','ninja','ninja -j 1',fixture,'python -m pytest -q','cargo test','go test ./...','dotnet build','npx tsc --noEmit','vitest run','node --test "a b.cjs"','npm run build && npm test','cargo build 2>&1 | Select-Object -Last 250']) assert(rewrite(c),c);
  for(const c of ['git status --porcelain','git diff','git log --format=%s','git status | Out-String','ninja -t clean','npm test; echo hi','node --test --test-reporter=tap','python -m pytest --junitxml=x','npm test -- --token=abc','git status # raw','Get-Content x','rg x','git push','npm run publish','npm test > file','npm test && git status','npm test $env:X','node --test "$env:NAME"','pytest --collect-only','node --test foo.json','eslint -f checkstyle src','npm test --pwd=abc','npm test --access-key=abc','vitest','npm test\nwhoami','node --test --watch','git status --short','node --test api-key.pem','npm test | ConvertFrom-Json','npm test | Select-Object -First 1','npm test && git push','npm test | Tee-Object -FilePath x | Measure-Object','npm test | Tee-Object -FilePath $env:TEMP','node --test "a; b"']) assert(!rewrite(c),c);
  process.env.CODEX_RTK_DISABLE='1';
  try { assert(!rewrite('git status')); } finally {delete process.env.CODEX_RTK_DISABLE;}
});
test('input contract emits no rewrite on unrelated or malformed events',()=>{
  for(const input of ['{',JSON.stringify({hook_event_name:'PostToolUse',tool_name:'Bash',tool_input:{command:fixture}}),JSON.stringify({hook_event_name:'PreToolUse',tool_name:'apply_patch',tool_input:{command:fixture}})]) {
    const r=spawnSync(exe,[],{input});
    assert.equal(r.status,0);assert.equal(r.stdout.length,0);
  }
});
test('new human evidence modes preserve automatic and machine boundaries',()=>{
  const session = '01a299c7-8680-7a33-ac40-8363ddae9b7e';
  assert.match(rewrite('python -m unittest -v test.test_textwrap'), /-Structured Stderr/);
  assert.match(rewrite('python -B -m unittest --verbose test.test_textwrap'), /-Structured Stderr/);
  assert.match(rewrite('python -m unittest test.test_textwrap'), /-Structured Store/);
  assert.match(rewrite('npm test'), /-Structured Store/);
  assert.match(rewrite('node fixture.cjs # rtk-stderr'), /-Structured Stderr/);
  assert.match(rewrite('python producer.py # rtk-pages'), /-Structured Pages/);
  assert.match(rewrite('python producer.py # rtk-repeat', session), /-Structured Repeat -SnapshotSession '01a299c7-8680-7a33-ac40-8363ddae9b7e'/);
  assert.match(rewrite('git status --short # rtk-repeat', session), /-Structured Repeat/);
  for (const c of ['python producer.py','python producer.py # raw','python producer.py # rtk-repeat',
    'python producer.py > results.json # rtk-pages','npm test | Tee-Object -FilePath x # rtk-stderr',
    'npm test && npm test # rtk-repeat','python -m unittest -v test.test_textwrap # raw']) {
    assert(!rewrite(c), c);
  }
  assert(!rewrite('python producer.py # rtk-repeat', "invalid'identity"));
  assert(!rewrite('npm test | Select-Object -Last 1 # rtk-repeat', session));
});
test('PowerShell producer failures and success survive filtering',()=>{
  for(const [c,status] of [['missing-rtk-test-app.exe',1],['Write-Error oops',1],['node -e "process.exit(7)"',7],['node -e "process.exit(0)"',0]]) {
    const r=ps(rewrite('npm test').replace('npm test',c));
    assert.equal(r.status,status,c+': '+r.stdout+r.stderr);
  }
});
test('producer failure folds only repetitions and keeps exact recovery',()=>{
  const r=ps(rewrite(fixture));
  assert.equal(r.status,1);assert.match(r.stdout,/UNIQUE_ERROR_462/);assert.match(r.stdout,/\[x250\]/);assert.match(r.stdout,/rtk-codex\.exe'.*recall [a-f0-9]{32} --full/);

});
test('oversize pipe passes all bytes through',()=>{
  const data=Buffer.alloc(9*1024*1024,97);
  const r=spawnSync(exe,['filter'],{input:data,maxBuffer:data.length+4096});
  assert.equal(r.status,0);assert(data.equals(r.stdout));
});
test('terminal Tee gets full input, quoted path works and chain preserves status',()=>{
  const dir=fs.mkdtempSync(join(scratch,'tee-'));
  fs.copyFileSync(join(__dirname,'failure.fixture.cjs'),join(dir,'space name.cjs'));
  const run=c=>spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',rewrite(c)],{env,cwd:dir,encoding:'utf8'});
  const cmd='node --test "space name.cjs"';
  const r=run(cmd+" 2>&1 | Tee-Object -FilePath 'raw test.txt'");
  assert.equal(r.status,1,r.stderr);assert.match(r.stdout,/\[x250\]/);assert.match(r.stdout,/rtk-codex\.exe'.*recall [a-f0-9]{32} --full/);
  const raw=fs.readFileSync(join(dir,'raw test.txt'),'utf8');
  assert.equal(raw.split('repeat identical build message').length-1,250);
  assert.match(raw,/UNIQUE_ERROR_462/);assert(!raw.includes('[full output:'));
  const hash=r.stdout.match(/recall ([a-f0-9]{32}) --full/)[1];
  const recall=spawnSync(exe,['recall',hash,'--full'],{env});
  assert.equal(recall.status,0);assert(recall.stdout.equals(fs.readFileSync(join(dir,'raw test.txt'))));
  const chain=run(cmd+' && node --test missing.cjs');
  assert.equal(chain.status,1);assert.match(chain.stdout,/UNIQUE_ERROR_462/);
  assert(!chain.stdout.includes('missing.cjs'));
});
