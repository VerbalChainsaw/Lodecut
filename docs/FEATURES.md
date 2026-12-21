# Supported commands

Automatic Git summaries include git status and git log with simple numeric counts. The build path handles selected npm, pnpm, yarn, bun, Node test, pytest, unittest, Cargo, Go, dotnet, Maven, Gradle, TypeScript, ESLint, Vitest run, Jest, Ruff, CMake, Make and MSBuild commands. The exact grammar and supported flags live in [pre.cjs](../src/pre.cjs).

Pipelines, redirection, compound scripts, quoted arguments, unknown switches, source reads, search tools and most structured formats remain unchanged. Use # raw for tool consumers that require exact output. The optional manual adapter supports filter, run, recall and Git summaries. See [skill instructions](../src/SKILL.md).
