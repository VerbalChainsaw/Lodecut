# Command coverage

The native hook accepts only complete commands in its [literal syntax rules](../src/rewrite.go). It never rewrites a substring inside an unknown expression.

| Request | Behavior |
|---|---|
| git status or git log -20 | RTK overview. Use raw Git for exact data |
| npm test, npm run build, node --test, python -m pytest, go test ./..., cargo test | Run once, merge text streams and compact verified results |
| node --test "space name.cjs" | Allow simple quoted relative paths |
| npm run build && npm test | Preserve PowerShell short-circuit behavior across two supported jobs |
| node --test 2>&1 followed by a pipe to Tee-Object -FilePath full.txt | The file receives the original data. Only the final terminal output is eligible |
| cargo build 2>&1 followed by a pipe to Select-Object -Last 250 | Select runs first. Only the selected result reaches the adapter |
| Pipelines with arbitrary consumers, multiple pipes, variable expansion, redirection to files, unrelated commands or unknown flags | Leave untouched |

The grammar also recognizes selected pnpm, yarn, bun, unittest, dotnet, Maven, Gradle, TypeScript, ESLint, Vitest run, Jest, Ruff, CMake, Make and MSBuild commands. Append # raw to bypass. The adapter can also run a noninteractive executable with run EXE ARG or filter captured text on stdin. Manual wrapping does not parse shell expressions.
