import { execFile } from "node:child_process";
import path from "node:path";

export const name = "lodecut-native";
export const inject = ["tools", "loader"];

// The explicit patch is the only opt-in. Never change producer execution,
// canonical value, permission policy, background jobs, or another plugin.
export function apply(ctx, config = {}) {
  const exe = config.executable;
  if (config.enabled !== true || typeof exe !== "string" || !path.isAbsolute(exe)) return;
  const pending = new Map();
  const observeOnly = config.observeOnly === true;
  const nativeFileContext = exec => !exec.parent && !exec.host &&
    ["read","grep","glob"].includes(exec.name);
  function fileContext(exec,result) {
    // Use the currently recorded working directory, not a tool argument's
    // file path. No reading of source or mutation of session state.
    let folder = exec.agent?.session?.header?.cwd ?? (exec.agent ? undefined : process.cwd());
    // The optional service may be unavailable to this loader fiber. The
    // session's verified original project remains a safe attribution.
    try { if (exec.agent) folder = ctx.get("workingDirectory")?.get(exec.agent.session) ?? folder; }
    catch { /* retain header attribution */ }
    if (typeof folder !== "string" || !path.isAbsolute(folder)) return;
    const text = textOf(result);
    const complete = !result.isError && typeof text === "string";
    return { event:"context", session:String(exec.agent?.session?.id ?? ("offline-"+process.pid)),
      call:String(exec.callId), folder, tool:exec.name,
      complete, failed:result.isError===true,
      ...(complete ? {visibleBytes:Buffer.byteLength(text,"utf8")} : {}) };
  }
  let warned = false;
  const textOf = (result) => result?.content?.length === 1 &&
    result.content[0]?.type === "text" && typeof result.content[0].text === "string"
    ? result.content[0].text : undefined;
  const nativeShell = (exec) => !exec.parent && !exec.host &&
    (exec.name === "bash" || exec.name === "pwsh") &&
    typeof exec.arguments?.command === "string";

  function conflict(allowWorkbench = false) {
    // Loader entries are the native actual configured graph, not package
    // presence. A disabled Workbench is safe; an enabled one is not.
    try {
      let own = 0;
      for (const entry of ctx.loader.entries()) {
        if (entry.disabled) continue;
        const key = String(entry.options?.name ?? "") + " " + String(entry.options?.id ?? "");
        if (!allowWorkbench && /dsh-rtk-workbench|rtk-workbench/i.test(key)) {
          if (!warned) ctx.logger.warn("Lodecut DSH idle: native RTK Workbench is enabled; no double compression");
          warned = true;
          return true;
        }
        if (/lodecut-dsh\.mjs|lodecut-native/i.test(key)) own++;
      }
      warned = false;
      return own !== 1;
    } catch {
      return true;
    }
  }

  function event(exec, result) {
    const v = result?.value;
    const session = String(exec.agent?.session?.id ?? ("offline-" + process.pid));
    // Canonical rc.4 native nonpersistent shell shape. Persistent shells
    // return a string without authoritative exit/completeness; fail open.
    const complete = !result.isError && v?.kind === "foreground" &&
      v.exitCode === 0 && v.signal === null && v.timedOut === false &&
      v.aborted === false && !v.stopped &&
      v.stdout?.truncated === false && !v.stdout.spillPath &&
      v.stderr?.truncated === false && !v.stderr.spillPath &&
      v.stderr.text === "" && typeof v.stdout.text === "string" &&
      typeof v.cwd === "string" && path.isAbsolute(v.cwd);
    const folder = typeof v?.cwd === "string" && path.isAbsolute(v.cwd) ? v.cwd : (typeof exec.arguments?.workdir === "string" && path.isAbsolute(exec.arguments.workdir) ? exec.arguments.workdir : undefined);
    if (!folder) return;
    return {
      event: "finished", session, call: String(exec.callId), folder,
      command: exec.arguments.command, shell: exec.name === "pwsh" ? "PowerShell" : "Bash",
      complete, exit: Number.isInteger(v?.exitCode) ? v.exitCode : undefined,
      failed: result.isError === true,
      output: complete ? v.stdout.text : "",
    };
  }

  function hook(payload, signal) {
    return new Promise(resolve => {
      if (signal?.aborted) return resolve(undefined);
      const opts = { cwd: payload.folder, windowsHide: true, timeout: 2500,
        maxBuffer: 1024 * 1024, ...(signal ? {signal} : {}) };
      let child;
      try {
        child = execFile(exe, ["agent-hook", "dsh"], opts, (error, stdout) => {
          if (error) {
            if (!signal?.aborted) ctx.logger.warn("Lodecut DSH local hook failed (raw result preserved)");
            return resolve(undefined);
          }
          if (!stdout) return resolve(undefined);
          try { resolve(JSON.parse(stdout)); }
          catch { ctx.logger.warn("Lodecut DSH invalid local hook response (raw result preserved)"); resolve(undefined); }
        });
        child.stdin.on("error", () => {});
        child.stdin.end(JSON.stringify(payload));
      } catch {
        ctx.logger.warn("Lodecut DSH local hook unavailable (raw result preserved)");
        resolve(undefined);
      }
    });
  }

  ctx.on("tools/post-execute", async (exec, result, next) => {
    const base = await next();
    if (observeOnly || base.kind !== "accept" || base.content !== undefined || base.value !== undefined ||
      !nativeShell(exec) || conflict() || exec.signal.aborted) return base;
    const e = event(exec, result);
    if (!e?.complete || textOf(result) !== e.output ||
      Buffer.byteLength(e.output) < 1200 ||
      Buffer.byteLength(e.output) > 256 * 1024) return base;
    const response = await hook({...e,event:"view"}, exec.signal);
    const view = response?.output;
    if (typeof view !== "string" || !view || exec.signal.aborted ||
      Buffer.byteLength(view) >= Buffer.byteLength(e.output)) return base;
    // Bound outstanding candidate state; only final materialized output
    // matching the candidate can be credited. Losing a receipt is unknown.
    if (pending.size >= 128) pending.delete(pending.keys().next().value);
    pending.set(exec.token,view);
    return {...base,content:[{type:"text",text:view}]};
  });

  ctx.on("tools/result", (exec, result) => {
    if (config.observeFileTools === true && nativeFileContext(exec) && !conflict(observeOnly)) {
      const e = fileContext(exec,result);
      if (e) return hook(e);
      return;
    }
    if (observeOnly) return;
    const proposed = pending.get(exec.token);
    pending.delete(exec.token);
    if (!nativeShell(exec) || conflict()) return;
    const e = event(exec,result);
    if (!e) return;
    const shown = textOf(result);
    const comparable = e.complete && (shown === e.output ||
      (typeof proposed === "string" && shown === proposed));
    // Record only the observed frozen native result. A changed downstream
    // policy, failed/cancelled command, or clipped result remains unknown.
    return hook({...e,complete:comparable,output:comparable ? e.output : "",
      shown:comparable ? shown : ""});
  });
}
