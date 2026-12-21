'use strict';
const fs = require('node:fs');
const path = require('node:path');
const quote = value => "'" + value.replaceAll("'", "''") + "'";
const file = name => path.join(__dirname, name);

// This is deliberately a grammar for a small subset of PowerShell, not a shell parser.
// Only literal tokens reach the script block. Everything else stays with Codex.
const jobs = [
  /^(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)$/,
  /^node --test(?: [\w./-]+)*$/,
  /^(?:python(?:3)? -m )?(?:pytest|unittest)(?: [\w./-]+)*$/,
  /^cargo (?:test|build|check|clippy)(?: --(?:workspace|all-targets|release|locked|offline|quiet))*$/,
  /^go (?:test|build|vet)(?: [\w./-]+)*$/,
  /^dotnet (?:test|build)(?: [\w./-]+)*$/,
  /^(?:mvn|gradle|gradlew) (?:test|build)$/,
  /^(?:npx )?(?:tsc|eslint|vitest run|jest)(?: [\w./-]+)*$/,
  /^(?:ruff check|cmake --build|msbuild)(?: [\w./-]+)*$/,
  /^make(?: (?:all|test|build|check))?$/
];
function rewrite(cmd) {
  if(typeof cmd !== 'string' || cmd.length > 2048 || process.env.CODEX_RTK_DISABLE === '1') return;
  if(!/^[\w./ -]+$/.test(cmd)) return;
  const c = cmd.trim().replace(/ +/g, ' ');
  if(!['rtk.exe','rtk.cjs','pipeline.toml','auto.ps1'].every(n=>fs.existsSync(file(n)))) return;
  if(/^git (?:status|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)$/.test(c))
    return "& " + quote(file('rtk.exe')) + " " + c;
  if(!jobs.some(pattern => pattern.test(c))) return;
  if(/secret|passwd|password|token|credential|auth|api[-_]?key|\.env|json|xml|junit|sarif|watch|reporter|interactive|\.pem/i.test(c)) return;
  // No response files, environment expansions, named outputs or arbitrary switches.
  for(const word of c.split(' ').slice(1)) {
    if(word.startsWith('-') && !/^(?:--test|-m|-q|-v|-vv|--quiet|--verbose|--noEmit|--runInBand|--workspace|--all-targets|--release|--locked|--offline|--build|--no-build|--no-restore)$/.test(word)) return;
    if(word.startsWith('/') || word==='..') return;
  }
  // Read $? in the producing scope. PowerShell resets it on leaving a script block.
  return "& " + quote(file('auto.ps1')) + " -Node " + quote(process.execPath) +
    " -Command { " + c + "; $rtkResult.Code = if (!$? -and !$LASTEXITCODE) { 1 } else { $LASTEXITCODE } }; exit $LASTEXITCODE";
}
if(require.main===module) {
  try {
    const event=JSON.parse(fs.readFileSync(0,'utf8').replace(/^\uFEFF/,''));
    if(event.hook_event_name==='PreToolUse' && event.tool_name==='Bash') {
      const command=rewrite(event.tool_input?.command);
      if(command) process.stdout.write(JSON.stringify({hookSpecificOutput:{
        hookEventName:'PreToolUse',permissionDecision:'allow',updatedInput:{command}
      }}));
    }
  } catch {} // An unknown input should leave the original command alone.
}
module.exports=rewrite;
