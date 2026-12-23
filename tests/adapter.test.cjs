const test = require('node:test');
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {join} = require('node:path');
const exe = join(__dirname,'../src/lodecut.exe');
const fs = require('node:fs');
const scratch=fs.mkdtempSync(join(require('node:os').tmpdir(),'rtk-tests-'));
process.env.LODECUT_STATE_DIR=join(scratch,'state');
test.after(()=>fs.rmSync(scratch,{recursive:true,force:true}));
function rewrite(command, session_id, tool_use_id, cwd){
  const input=JSON.stringify({hook_event_name:'PreToolUse',tool_name:'Bash',session_id,tool_use_id,cwd,tool_input:{command}});
  const r=spawnSync(exe,[],{input,encoding:'utf8'});
  assert.equal(r.status,0);
  return r.stdout?JSON.parse(r.stdout).hookSpecificOutput.updatedInput.command:undefined;
}
const fixture = 'node --test failure.fixture.cjs';
// A nested node --test exits early under the parent test runner environment.
const {NODE_TEST_CONTEXT,...env} = process.env;
const ps = cmd=>spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',cmd],{env,cwd:__dirname,encoding:'utf8'});
// A live preview can show some records before the remaining run is folded.
// Count the visible records plus the additional occurrences in each fold.
function representedRepeats(view, record) {
  // Node's TAP reporter puts "# " before what a test prints.
  const lines = view.split(/\r?\n/).map(line => line.replace(/^# /, ''));
  let count = 0;
  for (let i = 0; i < lines.length; i++) {
    if (lines[i] !== record) continue;
    const fold = /^\[x(\d+)\]$/.exec(lines[i+1] || '');
    count += fold ? Number(fold[1]) : 1;
  }
  return count;
}
test('single-command grammar and bypass',()=>{
  for (const c of ['git status','git log -20','npm test','pnpm run build','ninja','ninja -j 1',fixture,'python -m pytest -q','cargo test','go test ./...','dotnet build','npx tsc --noEmit','vitest run','node --test "a b.cjs"','npm run build && npm test','cargo build 2>&1 | Select-Object -Last 250']) assert(rewrite(c),c);
  for(const c of ['git status --porcelain','git diff','git log --format=%s','git status | Out-String','ninja -t clean','npm test; echo hi','node --test --test-reporter=tap','python -m pytest --junitxml=x','npm test -- --token=abc','git status # raw','Get-Content x','rg x','git push','npm run publish','npm test > file','npm test && git status','npm test $env:X','node --test "$env:NAME"','pytest --collect-only','node --test foo.json','eslint -f checkstyle src','npm test --pwd=abc','npm test --access-key=abc','vitest','npm test\nwhoami','node --test --watch','git status --short','node --test api-key.pem','npm test | ConvertFrom-Json','npm test | Select-Object -First 1','npm test && git push','npm test | Tee-Object -FilePath x | Measure-Object','npm test | Tee-Object -FilePath $env:TEMP','node --test "a; b"']) assert(!rewrite(c),c);
  process.env.LODECUT_DISABLE='1';
  try { assert(!rewrite('git status')); } finally {delete process.env.LODECUT_DISABLE;}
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
  assert.match(rewrite('npm test', session), /-Structured Rerun -SnapshotSession '01a299c7-8680-7a33-ac40-8363ddae9b7e' /);
  assert.match(rewrite('npm run build', session), /-Structured Rerun -SnapshotSession 'check:01a299c7-8680-7a33-ac40-8363ddae9b7e' /);
  assert(!rewrite('npm test # raw', session));
  assert.match(rewrite('node fixture.cjs # lodecut-stderr'), /-Structured Stderr/);
  assert.match(rewrite('python producer.py # lodecut-pages'), /-Structured Pages/);
  assert.match(rewrite('python producer.py # rtk-pages'), /-Structured Pages/);
  assert.match(rewrite('python producer.py # lodecut-repeat', session), /-Structured Repeat -SnapshotSession '01a299c7-8680-7a33-ac40-8363ddae9b7e'/);
  assert.match(rewrite('git status --short # lodecut-repeat', session), /-Structured Repeat/);
  for (const c of ['python producer.py','python producer.py # raw','python producer.py # lodecut-repeat',
    'python producer.py > results.json # lodecut-pages','npm test | Tee-Object -FilePath x # lodecut-stderr',
    'npm test && npm test # lodecut-repeat','python -m unittest -v test.test_textwrap # raw']) {
    assert(!rewrite(c), c);
  }
  assert(!rewrite('python producer.py # lodecut-repeat', "invalid'identity"));
  assert(!rewrite('npm test | Select-Object -Last 1 # lodecut-repeat', session));
});
test('automatic search groups repeated paths and observes the exact native result',()=>{
  const dir=fs.mkdtempSync(join(scratch,'rg-'));
  for (let i=0;i<3;i++){
    const parent=join(dir,`project${i}`,'long_component_name_for_repeated_terminal_paths');
    fs.mkdirSync(parent,{recursive:true});
    fs.writeFileSync(join(parent,'public_fixture.txt'),Array.from({length:48},(_,n)=>`RTK_SEARCH_TARGET match ${n} — literal evidence`).join('\n')+'\n');
  }
  const session='01a299c7-8680-7a33-ac40-8363ddae9b7e';
  const use='call_search_observation';
  // Independent rg runs can visit files in a different parallel traversal
  // order. Path sorting gives this byte-comparison control a fixed order.
  const cmd='rg -n -H --color never --sort path RTK_SEARCH_TARGET .';
  const actual=spawnSync('rg',['-n','-H','--color','never','--sort','path','RTK_SEARCH_TARGET','.'],{env,cwd:dir});
  assert.equal(actual.status,0);
  const wrapped=rewrite(cmd,session,use,dir);
  assert.match(wrapped,/-Structured Search/);
  assert.match(wrapped,/-ReceiptId '[a-f0-9]{32}'/);
  const view=spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',wrapped],{env,cwd:dir});
  assert.equal(view.status,0);
  assert.match(view.stdout.toString(),/@LDC-RG-1/);
  const h=view.stdout.toString().match(/recall ([a-f0-9]{32}) --full/)[1];
  const full=spawnSync(exe,['recall',h,'--full'],{env,cwd:dir});
  assert.equal(full.status,0);
  assert(full.stdout.equals(actual.stdout));
  assert(view.stderr.equals(actual.stderr));
  const metadata=join(scratch,'state','lodecut-output-state','hook-observations');
  const id=require('node:crypto').createHash('sha256').update(session+'\0'+use).digest('hex').slice(0,32);
  const observed=fs.readdirSync(metadata).flatMap(f=>fs.readFileSync(join(metadata,f),'utf8').trim().split('\n').map(JSON.parse)).filter(x=>x.id===id);
  const decision=observed.find(x=>x.kind==='decision'), completion=observed.find(x=>x.kind==='completion');
  assert.equal(decision.mode,'Search'); assert.equal(decision.decision,'rewrite');
  assert.equal(completion.mode,'Search'); assert.equal(completion.status,0);
  assert.equal(completion.complete,true); assert.equal(completion.raw_out_bytes,actual.stdout.length);
  assert.equal(completion.view_out_bytes,view.stdout.length); assert(completion.raw_out_bytes>completion.view_out_bytes);
  assert.equal(completion.raw_err_bytes,0); assert.equal(completion.view_err_bytes,0);
  const none=spawnSync('pwsh',['-NoProfile','-NonInteractive','-Command',rewrite('rg -n -H NO_MATCH_XYZ .',session,'call_no_matches',dir)],{env,cwd:dir});
  assert.equal(none.status,1); assert.equal(none.stdout.length,0);
  assert(!rewrite(cmd+' # raw',session,'call_raw_rg',dir));
  assert(!rewrite(cmd+' | Select-Object -First 1',session,'call_pipe_rg',dir));
});
test('PowerShell producer failures and success survive filtering',()=>{
  for(const [c,status] of [['missing-rtk-test-app.exe',1],['Write-Error oops',1],['node -e "process.exit(7)"',7],['node -e "process.exit(0)"',0]]) {
    const r=ps(rewrite('npm test').replace('npm test',c));
    assert.equal(r.status,status,c+': '+r.stdout+r.stderr);
  }
});
test('producer failure folds only repetitions and keeps exact recovery',()=>{
  const r=ps(rewrite(fixture));
  assert.equal(r.status,1);assert.match(r.stdout,/UNIQUE_ERROR_462/);
  assert.match(r.stdout,/\[x\d+\]/);
  assert.equal(representedRepeats(r.stdout,'repeat identical build message'),250);
  const id=r.stdout.match(/lodecut\.exe'.*recall ([a-f0-9]{32}) --full/)[1];
  const recovered=spawnSync(exe,['recall',id,'--full'],{env,encoding:'utf8'});
  assert.equal(recovered.status,0);assert.match(recovered.stdout,/UNIQUE_ERROR_462/);
  assert.equal(representedRepeats(recovered.stdout,'repeat identical build message'),250);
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
  assert.equal(r.status,1,r.stderr);assert.match(r.stdout,/\[x\d+\]/);
  assert.equal(representedRepeats(r.stdout,'repeat identical build message'),250);
  assert.match(r.stdout,/lodecut\.exe'.*recall [a-f0-9]{32} --full/);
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
