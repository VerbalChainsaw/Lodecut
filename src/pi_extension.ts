// Added by Lodecut. Only completed shell results are transformed; permission,
// command execution and nontext/error results stay under the host's control.
import type { ChildProcess } from "node:child_process"
import { spawn } from "node:child_process"

const program: string = __LODECUT__
const host: string = __HOST__
const limit = 8 * 1024 * 1024

function request(message: object): Promise<{ output?: string }> {
  return new Promise(resolve => {
    let child: ChildProcess
    try {
      child = spawn(program, ["agent-hook", host], { stdio: ["pipe", "pipe", "ignore"], windowsHide: true })
    } catch {
      resolve({})
      return
    }
    let answer = ""
    let finished = false
    const finish = (value: { output?: string } = {}) => {
      if (finished) return
      finished = true
      clearTimeout(timer)
      resolve(value)
    }
    const timer = setTimeout(() => { child.kill(); finish() }, 8000)
    child.on("error", () => finish())
    child.on("close", code => {
      if (code !== 0) return finish()
      try {
        const value = JSON.parse(answer)
        finish(typeof value?.output === "string" ? {output: value.output} : {})
      } catch { finish() }
    })
    child.stdout?.setEncoding("utf8")
    child.stdout?.on("data", (chunk: string) => {
      answer += chunk
      if (answer.length > limit) { child.kill(); finish() }
    })
    child.stdin?.on("error", () => finish())
    child.stdin?.end(JSON.stringify(message))
  })
}

export default function lodecut(pi: any) {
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
    if (typeof session !== "string" || typeof folder !== "string") return
    const shell = event.toolName === "powershell" ? "PowerShell" : "Bash"
    let status = details.exitCode ?? structured?.exit_code
    if (!Number.isInteger(status)) status = undefined
    const raw = async () => {
      await request({event:"raw", session, folder, command, output:text, shell, exit:status, failed:event.isError===true, call:event.toolCallId})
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
    const result = await request({
      event: "after", session, folder, command, output: text,
      shell,
      exit: 0, call: event.toolCallId,
    })
    // Do not replace details or isError. Other extension handlers, rendering,
    // and the native producer's status remain intact.
    if (typeof result.output === "string") return { content: [{ ...event.content[0], text: result.output }], ...(structured === undefined ? {} : {structuredContent: {...structured, output: result.output}}) }
  })
  pi.on("session_compact", async (_event: unknown, ctx: any) => {
    const session = ctx.sessionManager?.getSessionId?.()
    if (typeof session === "string") await request({event: "compact", session})
  })
}


