// Added by Lodecut. After a shell command has ended, Lodecut gets its text and
// may answer with a shorter one. On any problem the text stays as it is.
import { spawn } from "node:child_process"

const program = __LODECUT__

const ask = (message) =>
  new Promise((resolve) => {
    let answer = ""
    const child = spawn(program, ["agent-hook", "opencode"], { stdio: ["pipe", "pipe", "ignore"], windowsHide: true })
    const timer = setTimeout(() => child.kill(), 10000)
    const done = () => {
      clearTimeout(timer)
      try {
        resolve(JSON.parse(answer))
      } catch {
        resolve({})
      }
    }
    child.on("error", done)
    child.on("close", done)
    child.stdout.setEncoding("utf8")
    child.stdout.on("data", (text) => (answer += text))
    child.stdin.on("error", () => {})
    child.stdin.end(JSON.stringify(message))
  })

export const Lodecut = async ({ directory }) => ({
  "tool.execute.after": async (input, output) => {
    if (input.tool !== "bash" || typeof output?.output !== "string" || output.output.length < 400) return
    const answer = await ask({
      event: "after",
      session: input.sessionID,
      call: input.callID,
      folder: input.args?.workdir || directory,
      command: input.args?.command,
      output: output.output,
      exit: output.metadata?.exit,
      file: output.metadata?.truncated ? output.metadata.outputPath || "?" : undefined,
    })
    if (typeof answer.output === "string") output.output = answer.output
  },
  "experimental.session.compacting": async (input) => {
    await ask({ event: "compact", session: input.sessionID })
  },
})
