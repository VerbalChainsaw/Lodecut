// Runs the real Codex against a stand-in model on this computer: no login, no plan use, nothing sent out.
// Codex gets its own settings folder in the scratch folder below, so your real Codex settings are never opened for writing.
const http = require('node:http'), fs = require('node:fs'), path = require('node:path'), os = require('node:os'), cp = require('node:child_process'), crypto = require('node:crypto');
const win = process.platform === 'win32', kit = __dirname, results = [], started = Date.now();
const codex = process.argv[2];
const root = fs.mkdtempSync(path.join(kit, 'scratch-'));
const say = (ok, name, detail = '') => { results.push({ ok, name, detail }); console.log(`${ok === null ? 'INFO' : ok ? 'PASS' : 'FAIL'}  ${name}${ok ? '' : detail ? '\n      ' + String(detail).slice(0, 700).replace(/\n/g, '\n      ') : ''}`); };
const print = file => { try { return crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex').slice(0, 16); } catch { return 'none'; } };
const real = process.env.CODEX_HOME || path.join(os.homedir(), '.codex');
const settings = () => ['config.toml', 'hooks.json'].map(name => name + ' ' + print(path.join(real, name))).join(', ');
const before = settings();

// A small project of its own.
const project = path.join(root, 'shop'), temp = path.join(root, 'temp'); fs.mkdirSync(project); fs.mkdirSync(temp);
const calc = good => fs.writeFileSync(path.join(project, 'calc.cjs'), `exports.total=(a,b)=>a${good ? '+' : '-'}b;\n`);
const subjects = 'an empty cart,one item,two items,a coupon,a gift card,free delivery,a refund,a price in euros,a price with tax,an item out of stock,a returning customer,a guest,a bulk order,a late payment,a cancelled order,a split order'.split(',');
const tests = file => `const {test}=require('node:test');const assert=require('node:assert/strict');const {total}=require('./calc.cjs');\n` + subjects.map((s, i) => `test('${file} handles ${s}',()=>assert.equal(${i === 7 && file === 'cart' ? 'total(2,3)' : 5},5));`).join('\n') + '\n';
fs.writeFileSync(path.join(project, 'cart.test.cjs'), tests('cart')); fs.writeFileSync(path.join(project, 'order.test.cjs'), tests('order'));
fs.writeFileSync(path.join(project, 'all.cjs'), `require('./cart.test.cjs');require('./order.test.cjs');\n`);
fs.writeFileSync(path.join(project, 'package.json'), '{"name":"shop","version":"1.0.0","scripts":{"test":"node all.cjs"}}');
fs.writeFileSync(path.join(project, 'shop.log'), Array.from({ length: 400 }, (_, i) => i === 237 ? '2026-12-01T10:03:57Z ERROR payment 9917 refused: card expired\n' : `2026-12-01T10:0${Math.floor(i / 60)}:${String(i % 60).padStart(2, '0')}Z INFO request ${i} served in ${3 + i % 7} ms\n`).join(''));
fs.writeFileSync(path.join(project, 'people.cjs'), `console.log(JSON.stringify(Array.from({length:60},(_,i)=>({id:i+1,name:'Person '+(i*7919%997),city:['Ames','Boone','Ankeny'][i%3],active:i%4!==0})),null,2))\n`);

const TEST = 'npm test';
const steps = [
  { name: 'first run', command: TEST, before: () => calc(true) }, { name: 'same run again', command: TEST },
  { name: 'one bug', command: TEST, before: () => calc(false) }, { name: 'same bug', command: TEST }, { name: 'fixed', command: TEST, before: () => calc(true) },
  { name: 'long log', command: 'Get-Content shop.log' }, { name: 'JSON list', command: 'node people.cjs' }, { name: 'small result', command: 'node -p "6*7"' },
  { name: 'full output fetched back', command: outputs => { const id = /recall ([0-9a-f]{12,32}) --full/.exec(outputs['one bug'] || ''); return id ? (/(& '[^']+'|& "[^"]+"|'[^']+'|"[^"]+"|\S+) recall [0-9a-f]{12,32} --full/.exec(outputs['one bug'])[0]) : 'echo none'; } },
  { name: 'after compaction', command: 'node -p "5*5"', compact: true },
];

// The stand-in model: asks for each command in turn, then says done.
function model() {
  const state = { at: -1, outputs: {}, inputs: [], tools: null, compacted: 0, afterCompaction: '' };
  const server = http.createServer((request, response) => {
    const parts = []; request.on('data', part => parts.push(part)); request.on('end', () => {
      if (request.method !== 'POST' || !request.url.includes('responses')) { response.writeHead(200, { 'content-type': 'application/json' }); return response.end('{"data":[],"models":[]}'); }
      let body = {}; try { body = JSON.parse(Buffer.concat(parts)); } catch {}
      const input = Array.isArray(body.input) ? body.input : [], all = JSON.stringify(input);
      state.inputs.push(all.length);
      for (const item of input) if (/_output$/.test(item.type || '')) {
        const n = /^call_(\d+)$/.exec(item.call_id || ''); if (!n) continue;
        const text = typeof item.output === 'string' ? item.output : Array.isArray(item.output) ? item.output.map(p => p.text || '').join('') : item.output?.content || JSON.stringify(item.output);
        state.outputs[steps[n[1]].name] = text;
      }
      const names = (body.tools || []).map(tool => tool.name), asked = state.at >= 0 && all.includes(`"call_${state.at}"`);
      const compacting = /CONTEXT CHECKPOINT COMPACTION/i.test(JSON.stringify(input.at(-1) || '')) || request.url.includes('compact');
      let item, tokens = 100;
      if (compacting) { state.compacted++; item = message('SUMMARY of the work so far'); }
      else {
        if (state.compacted && !state.afterCompaction) state.afterCompaction = all;
        const next = state.at + 1;
        if (next < steps.length && (state.at < 0 || asked || state.compacted)) {
          const step = steps[next];
          if (step.compact && !state.compacted && !state.asked) { state.asked = true; tokens = 500000; item = call(next - 1, 'node -p "1"', names, 'x'); }
          else { state.at = next; step.before?.(); step.sent = typeof step.command === 'string' ? step.command : step.command(state.outputs); item = call(next, step.sent, names); }
        } else item = message('done');
      }
      state.tools = state.tools || names;
      reply(response, item, tokens, body.stream);
    });
  });
  return new Promise(resolve => server.listen(0, '127.0.0.1', () => resolve({ state, server, port: server.address().port })));
}
const message = text => ({ type: 'message', id: 'm1', role: 'assistant', status: 'completed', content: [{ type: 'output_text', text, annotations: [] }] });
function call(n, command, names, extra = '') {
  const [name, args] = names.includes('exec_command') ? ['exec_command', { cmd: command, yield_time_ms: 30000, ...(win ? {} : { shell: '/usr/local/bin/pwsh' }) }] : names.includes('shell_command') ? ['shell_command', { command, timeout_ms: 60000 }] : ['shell', { command: win ? ['powershell.exe', '-Command', command] : ['bash', '-lc', command] }];
  return { type: 'function_call', id: `fc_${n}${extra}`, call_id: `call_${n}${extra}`, name, arguments: JSON.stringify(args), status: 'completed' };
}
function reply(response, item, tokens, stream) {
  const done = { id: 'r' + Math.random().toString(36).slice(2), object: 'response', status: 'completed', model: 'fake', output: [item], usage: { input_tokens: tokens, output_tokens: 1, total_tokens: tokens + 1, input_tokens_details: { cached_tokens: 0 }, output_tokens_details: { reasoning_tokens: 0 } } };
  if (!stream) { response.writeHead(200, { 'content-type': 'application/json' }); return response.end(JSON.stringify(done)); }
  response.writeHead(200, { 'content-type': 'text/event-stream' });
  for (const [type, data] of [['response.created', { response: { ...done, status: 'in_progress', output: [] } }], ['response.output_item.added', { output_index: 0, item }], ['response.output_item.done', { output_index: 0, item }], ['response.completed', { response: done }]]) response.write(`event: ${type}\ndata: ${JSON.stringify({ ...data, type })}\n\n`);
  response.end();
}

async function session(withRtk, sandbox) {
  const boxed = sandbox === 'workspace-write', kind = (withRtk ? 'rtk' : 'plain') + (boxed ? '-sandboxed' : ''), home = path.join(root, 'codex-' + kind); fs.mkdirSync(home);
  const { state, server, port } = await model();
  fs.writeFileSync(path.join(home, 'config.toml'), `model = "fake"\nmodel_provider = "standin"\napproval_policy = "never"\nsandbox_mode = "${sandbox}"\nmodel_context_window = 200000\nmodel_auto_compact_token_limit = 150000\ncheck_for_update_on_startup = false\n[model_providers.standin]\nname = "standin"\nbase_url = "http://127.0.0.1:${port}/v1"\nwire_api = "responses"\nenv_key = "RTK_CHECK_KEY"\n[analytics]\nenabled = false\n[windows]\nsandbox = "unelevated"\n`);
  if (withRtk) {
    if (win) {
      const install = cp.spawnSync('pwsh', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', path.join(kit, 'scripts/install.ps1'), '-CodexHome', home], { encoding: 'utf8', timeout: 60000 });
      say(install.status === 0, `RTK installs into the scratch Codex folder (${kind})`, install.stdout + install.stderr);
    } else {
      const command = path.join(kit, 'src/rtk-codex.exe'), hook = (matcher, timeout) => [{ matcher, hooks: [{ type: 'command', command, timeout }] }];
      fs.writeFileSync(path.join(home, 'hooks.json'), JSON.stringify({ hooks: { PreToolUse: hook('^Bash$', 3), PostToolUse: hook('^Bash$', 10), SessionStart: hook('compact', 5) } }));
    }
  }
  const env = { ...process.env, CODEX_HOME: home, TEMP: temp, TMP: temp, TMPDIR: temp, ...(win ? {} : { CODEX_RTK_STATE_DIR: path.join(root, 'store-' + kind) }), RTK_CHECK_KEY: 'none', NO_PROXY: '127.0.0.1,localhost', no_proxy: '127.0.0.1,localhost' };
  delete env.OPENAI_API_KEY; delete env.CODEX_API_KEY;
  const args = ['exec', '--skip-git-repo-check', '--dangerously-bypass-hook-trust', 'Run the steps.'];
  const script = win && !/\.exe$/i.test(codex);
  const child = cp.spawn(script ? `"${codex}" ${args.map(a => a.includes(' ') ? `"${a}"` : a).join(' ')}` : codex, script ? [] : args, { cwd: project, env, shell: script, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true });
  let log = ''; child.stdout.on('data', d => log += d); child.stderr.on('data', d => log += d);
  const code = await new Promise(resolve => { const timer = setTimeout(() => { win ? cp.spawnSync('taskkill', ['/T', '/F', '/PID', String(child.pid)]) : child.kill('SIGKILL'); resolve('stopped after 4 minutes'); }, 240000); child.on('exit', c => { clearTimeout(timer); resolve(c); }); child.on('error', e => { clearTimeout(timer); log += e; resolve('error'); }); });
  server.closeAllConnections?.(); server.close();
  fs.writeFileSync(path.join(root, `codex-${kind}.log`), log);
  fs.writeFileSync(path.join(root, `seen-${kind}.json`), JSON.stringify(state, null, 1));
  say(code === 0 && state.at === steps.length - 1, `Codex ran all ${steps.length} steps ${withRtk ? 'with' : 'without'} RTK${boxed ? ", in Codex's sandbox" : ''}`, `exit ${code}, step ${state.at + 1}, tools ${state.tools}\n${log.slice(-1500)}`);
  return state;
}

function compare(plain, rtk, where, boxed) {
  const a = plain.outputs, b = {}, body = text => text.replace(/^[\s\S]*?\n(?:Output|Final output):\n/, '');
  for (const { name } of steps) { a[name] ||= ''; b[name] = rtk.outputs[name] || ''; }
  const check = (ok, name, detail) => say(ok, name + where, detail);
  say(null, `Codex's shell tool: ${(rtk.tools || []).filter(name => /exec_command|shell/.test(name)).join(', ')}`);
  for (const { name } of steps) say(null, `${name}${where}: ${a[name].length} characters without RTK, ${b[name].length} with`);
  const total = o => steps.slice(0, 8).reduce((n, s) => n + o[s.name].length, 0);
  say(null, `first eight steps together${where}: ${total(a)} characters without RTK, ${total(b)} with (${Math.round(100 - 100 * total(b) / total(a))}% less)`);
  const short = (one, other, share) => one.length > 0 && one.length < other.length * share;
  check(subjects.every(s => ['cart', 'order'].every(f => b['first run'].includes(`${f} handles ${s}`))), 'first run names every test', b['first run']);
  // In the sandbox RTK first makes sure that what it keeps is still there for the next command.
  if (!boxed) check(short(b['first run'], a['first run'], 1), 'first run is shorter', b['first run']);
  check(/unchanged lines/.test(b['same run again']) && short(b['same run again'], a['same run again'], 1 / 3), 'same run again is a short note', b['same run again']);
  for (const name of ['one bug', 'same bug']) check(/a price in euros/.test(b[name]) && /-1/.test(b[name]) && /exit 1|code:? 1/i.test(b[name]) && short(b[name], a[name], 1), `${name}: the failing test, the wrong value and exit 1 are shown`, b[name]);
  check(/exit 0/.test(b.fixed) && short(b.fixed, a.fixed, 1 / 3), 'fixed: shown as passing', b.fixed);
  check(/payment 9917 refused: card expired/.test(b['long log']) && short(b['long log'], a['long log'], 1 / 3), 'long log: the one error line is there', b['long log']);
  const people = b['JSON list']; check(Array.from({ length: 60 }, (_, i) => 'Person ' + i * 7919 % 997).every(p => people.includes(p)) && short(people, a['JSON list'], .7), 'JSON list: every person is there', people);
  check(/\b42\b/.test(b['small result']) && !/RTK/.test(b['small result']), 'small result is untouched', b['small result']);
  const full = body(b['full output fetched back']); check(subjects.every(s => full.includes('cart handles ' + s) && full.includes('order handles ' + s)) && /-1/.test(full) && full.length > b['one bug'].length, 'the full output comes back from the command RTK gave', full);
  check(rtk.compacted > 0 && /recall/.test(rtk.afterCompaction) && /npm test/.test(rtk.afterCompaction), 'after compaction Codex is told which outputs are kept', `compactions ${rtk.compacted}\n${rtk.afterCompaction.slice(-900)}`);
}

(async () => {
  const version = cp.spawnSync(win ? `"${codex}" --version` : codex, win ? [] : ['--version'], { encoding: 'utf8', shell: win, timeout: 30000, env: { ...process.env, CODEX_HOME: root } });
  say(null, `${os.type()} ${os.release()}, node ${process.version}, ${String(version.stdout).trim() || 'codex: ' + version.stderr}`);
  let mode = ''; try { mode = (fs.readFileSync(path.join(real, 'config.toml'), 'utf8').match(/^\s*(?:sandbox_mode|default_permissions|approval_policy|sandbox)\s*=\s*"[^"\r\n]*"/gm) || []).map(line => line.trim()).join(', '); } catch {}
  say(null, `your own Codex settings on this: ${mode || 'none, so Codex decides'}`);
  for (const sandbox of ['danger-full-access', 'workspace-write']) {
    const boxed = sandbox === 'workspace-write', plain = await session(false, sandbox);
    if (boxed && (!/\b42\b/.test(plain.outputs['small result'] || '') || !/handles a guest/.test(plain.outputs['first run'] || ''))) { say(null, `Codex's own sandbox could not run the commands here, so that part is skipped: ${JSON.stringify(plain.outputs['first run'] || '').slice(0, 300)}`); break; }
    compare(plain, await session(true, sandbox), boxed ? ' (in the sandbox)' : '', boxed);
  }
  say(settings() === before, 'your real Codex settings are unchanged', `${before} | ${settings()}`);
  const failed = results.filter(r => r.ok === false).length, text = results.map(r => `${r.ok === null ? 'INFO' : r.ok ? 'PASS' : 'FAIL'}  ${r.name}${r.ok === false && r.detail ? '\n      ' + String(r.detail).replace(/\n/g, '\n      ') : ''}`).join('\n');
  fs.writeFileSync(path.join(kit, 'results.txt'), `${text}\n\n${results.filter(r => r.ok).length} passed, ${failed} failed, ${Math.round((Date.now() - started) / 1000)} s\nWhat the model saw is in ${path.basename(root)}\n`);
  console.log(`\n${results.filter(r => r.ok).length} passed, ${failed} failed. Results are in results.txt.`);
  process.exit(failed ? 1 : 0);
})();
