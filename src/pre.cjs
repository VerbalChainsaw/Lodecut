'use strict';
const fs = require('node:fs');
const path = require('node:path');
function rewrite(cmd) {
  if(typeof cmd!=='string' || cmd.length>2048 || process.env.CODEX_RTK_DISABLE==='1') return;
  const c=cmd.trim();
  // Single, plain commands only. Keep quoted values, shell syntax and data formats raw.
  if(!/^[a-zA-Z0-9_.:/= -]+$/.test(c) || /(?:secret|password|token|credential|auth|api[-_]?key|json|xml|junit|sarif|porcelain|--format|--output|--reporter|--collect-only|--list|--watch|--debug|--verbose-env|--showconfig|--print|--env|--config|--help|--version|--%|(?:^| )--(?: |$))/i.test(c)) return;
  const file = name=>path.join(__dirname,name);
  if(!['rtk.exe','rtk.cjs','pipeline.toml','auto.ps1'].every(n=>fs.existsSync(file(n)))) return;
  const quote = v=>"'"+v.replaceAll("'","''")+"'";
  if(/^git (?:status|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}|--max-count=[0-9]{1,4}))?)$/.test(c))
    return "& "+quote(file('rtk.exe'))+" "+c;
  if(!/^(?:(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|node --test|(?:python(?:3)? -m )?(?:pytest|unittest)|cargo (?:test|build|check|clippy)|go (?:test|build|vet)|dotnet (?:test|build)|(?:mvn|gradle|gradlew) (?:test|build)|(?:npx )?(?:tsc|eslint|vitest|jest)|ruff check|cmake --build|make|msbuild)(?: |$)/.test(c)) return;
  if(/(?:^| )(?:-[A-Za-z]*[eE]|-o|-p|-[iI]|[a-zA-Z_]\w*=)/.test(c)) return;
  return "& "+quote(file('auto.ps1'))+" { "+c+" }; exit $LASTEXITCODE";
}
if(require.main===module) {
  try {
    const e=JSON.parse(fs.readFileSync(0,'utf8').replace(/^\uFEFF/,''));
    if(e.hook_event_name==='PreToolUse' && e.tool_name==='Bash') {
      const command=rewrite(e.tool_input?.command);
      if(command) process.stdout.write(JSON.stringify({hookSpecificOutput:{
        hookEventName:'PreToolUse',permissionDecision:'allow',updatedInput:{command}
      }}));
    }
  } catch {} // No rewrite if this host uses another input shape.
}
module.exports=rewrite;
