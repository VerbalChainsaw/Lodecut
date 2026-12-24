// Added by Lodecut. Only completed shell results are transformed; permission,
// command execution and nontext/error results stay under the host's control.
import type { ChildProcess } from "node:child_process"
import { spawn } from "node:child_process"
import { createHash } from "node:crypto"

const program: string = __LODECUT__
const host: string = __HOST__
const limit = 8 * 1024 * 1024

// The host can still run when the local adapter is missing, timed out or
// malformed. Warn once per failure category, without printing commands,
// paths, exception contents, stderr or input/output.
const warnings = new Set<string>()
function warnFailure(reason: string) {
  if (warnings.has(reason)) return
  warnings.add(reason)
  try { console.warn("Lodecut " + host + " hook " + reason + " (local reply unavailable; savings not confirmed)") } catch {}
}

function request(message: object): Promise<{ output?: string; systemMessage?: string }> {
  return new Promise(resolve => {
    let child: ChildProcess
    try {
      child = spawn(program, ["agent-hook", host], { stdio: ["pipe", "pipe", "ignore"], windowsHide: true })
    } catch {
      warnFailure("unavailable")
      resolve({})
      return
    }
    let answer = ""
    let finished = false
    const finish = (value: { output?: string; systemMessage?: string } = {}) => {
      if (finished) return
      finished = true
      clearTimeout(timer)
      resolve(value)
    }
    const fail = (reason: string, terminate = false) => {
      if (finished) return
      warnFailure(reason)
      finish()
      if (terminate) { try { child.kill() } catch {} }
    }
    const timer = setTimeout(() => fail("timed out", true), 8000)
    child.on("error", () => fail("unavailable"))
    child.on("close", code => {
      if (finished) return
      if (code !== 0) return fail("exited unsuccessfully")
      if (!answer.trim()) return finish() // no replacement or notice is legitimate
      try {
        const value = JSON.parse(answer)
        if (!value || typeof value !== "object" || Array.isArray(value) ||
            (value.output !== undefined && typeof value.output !== "string") ||
            (value.systemMessage !== undefined && typeof value.systemMessage !== "string")) return fail("invalid reply")
        finish({...(typeof value.output === "string" ? {output: value.output} : {}), ...(typeof value.systemMessage === "string" ? {systemMessage: value.systemMessage} : {})})
      } catch { fail("invalid reply") }
    })
    child.stdout?.setEncoding("utf8")
    child.stdout?.on("data", (chunk: string) => {
      if (finished) return
      answer += chunk
      if (answer.length > limit) fail("oversize reply", true)
    })
    child.stdin?.on("error", () => fail("input failed", true))
    try { child.stdin?.end(JSON.stringify(message)) } catch { fail("input failed", true) }
  })
}

function lastStatus(ctx: any, message?: string) {
  // Native Pi footer only. No model message or tool result mutation for UI.
  // The existing Core display mode controls whether the message is present.
  if (host !== "pi" || ctx.hasUI !== true || typeof ctx.ui?.setStatus !== "function") return
  try { ctx.ui.setStatus("lodecut-last", message ? message.replace("Lodecut |", "Lodecut last |") : undefined) } catch {}
}

// Store only bounded metadata and hashes, never copies of terminal output.
// The native end event contains the post-extension result used in tool history.
type Pending = {
  session: string; folder: string; command: string; shell: string; call: string
  exit?: number; failed: boolean; comparable: boolean
  rawBytes: number; rawHash?: string; viewHash?: string
}
function fingerprint(text: string, structured: any): string {
  const shape = structured === undefined ? ["absent"] :
    structured !== null && typeof structured === "object" ? ["object", Object.keys(structured).sort().map(k => [k, structured[k]])] : ["value", structured]
  return createHash("sha256").update(JSON.stringify([text, shape])).digest("hex")
}

export default function lodecut(pi: any) {
  const pending = new Map<string, Pending>()
  const key = (session: string, call: string) => JSON.stringify([session, call])
  const remember = (p: Pending) => {
    if (pending.size >= 128) pending.delete(pending.keys().next().value!)
    pending.set(key(p.session, p.call), p)
  }
  pi.on("tool_result", async (event: any, ctx: any) => {
    if (event.toolName !== "bash" && !(host === "pi" && event.toolName === "powershell")) return
    if (event.parentToolCallId) return
    if (event.content?.length !== 1 || event.content[0]?.type !== "text") return
    const command = event.input?.command
    const text = event.content[0]?.text
    const details = event.details || {}
    const structured = event.structuredContent
    if (typeof command !== "string" || typeof text !== "string" || text.length > limit) return
    const session = ctx.sessionManager?.getSessionId?.()
    const folder = details.cwd || event.input?.cwd || ctx.cwd
    if (typeof session !== "string" || typeof folder !== "string" || typeof event.toolCallId !== "string" || command.length > 65536) return
    const shell = event.toolName === "powershell" ? "PowerShell" : "Bash"
    let status = details.exitCode ?? structured?.exit_code
    if (!Number.isInteger(status)) status = undefined
    const meta = {session, folder, command, shell, exit:status, failed:event.isError===true, call:event.toolCallId}
    const raw = async () => {
      if (host === "pi") {
        remember({...meta, comparable:false, rawBytes:0})
        return
      }
      const result = await request({event:"raw", ...meta, output:text})
      lastStatus(ctx,result.systemMessage)
      return undefined
    }
    if (event.isError || text.length < 400) return raw()
    // Recent Pi returns a second copy of ordinary shell text for the structured
    // tool API. For direct top-level calls only, replace both identical copies
    // together, leaving status/timing intact; never change arbitrary structured
    // results or programmatic nested calls.
    if (structured !== undefined && (host !== "pi" || !structured ||
        structured.output !== text || structured.truncated !== false ||
        structured.exit_code !== 0 ||
        Object.keys(structured).some(key => !["output", "truncated", "exit_code", "wall_time_seconds"].includes(key)))) return raw()
    // A truncated, background, cancelled, already-minimized, or incomplete
    // host result cannot be represented as an exact whole command result.
    if (details.truncation?.truncated || details.fullOutputPath || details.fullOutputError ||
        details.outputIncomplete || details.timedOut || details.async || details.service ||
        details.backgroundJobs?.length || details.meta?.truncation || details.meta?.artifactError ||
        details.meta?.minimized || details.meta?.pagedSource || details.spotlight ||
        (details.exitCode !== undefined && details.exitCode !== 0)) return raw()
    if (host === "pi" && Buffer.byteLength(text) > limit) return raw()
    const result = await request({
      event: host === "pi" ? "view" : "after", ...meta, output: text, exit: 0,
    })
    if (host === "pi") {
      const view = result.output
      remember({...meta, exit:0, comparable:true, rawBytes:Buffer.byteLength(text), rawHash:fingerprint(text, structured),
        ...(typeof view === "string" ? {viewHash:fingerprint(view, structured === undefined ? undefined : {...structured, output:view})} : {})})
    } else lastStatus(ctx,result.systemMessage)
    // Do not replace details or isError. Other extension handlers, rendering,
    // and the native producer's status remain intact.
    if (typeof result.output === "string") return { content: [{ ...event.content[0], text: result.output }], ...(structured === undefined ? {} : {structuredContent: {...structured, output: result.output}}) }
  })
  if (host === "pi") pi.on("tool_execution_end", async (event: any, ctx: any) => {
    if (event.parentToolCallId || (event.toolName !== "bash" && event.toolName !== "powershell")) return
    const session = ctx.sessionManager?.getSessionId?.()
    if (typeof session !== "string" || typeof event.toolCallId !== "string") return
    const id = key(session, event.toolCallId)
    const p = pending.get(id)
    pending.delete(id)
    if (!p) { lastStatus(ctx); return }
    const result = event.result
    const text = result?.content?.length === 1 && result.content[0]?.type === "text" ? result.content[0].text : undefined
    let complete = false, viewBytes = 0
    if (p.comparable && event.isError !== true && typeof text === "string" && Buffer.byteLength(text) <= limit) {
      const hash = fingerprint(text, result.structuredContent)
      complete = hash === p.rawHash || hash === p.viewHash
      if (complete) viewBytes = Buffer.byteLength(text)
    }
    const reply = await request({event:"finished", session:p.session, folder:p.folder, command:p.command, shell:p.shell,
      call:p.call, exit:p.exit, failed:p.failed || event.isError===true, complete, rawBytes:complete ? p.rawBytes : 0, viewBytes})
    lastStatus(ctx,reply.systemMessage)
  })
  pi.on("session_compact", async (_event: unknown, ctx: any) => {
    const session = ctx.sessionManager?.getSessionId?.()
    if (typeof session === "string") await request({event: "compact", session})
  })
}


