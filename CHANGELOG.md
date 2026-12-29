# Changelog

## 1.0.0 (2026-12-29)

First public release.

- Process tree of AI programs (Claude Code, Codex, Copilot, Gemini, Ollama and others) with everything they start.
- Tells apart CLI, desktop app, editor, model server and extension.
- CPU per core, private memory, both with history; colored CPU bars.
- Network targets per process: service, operator, peer process on the same machine, listening ports, databases.
- "Network" tab: open and recently closed connections grouped by target, with filters and traffic volume
  (on Linux without root, except for containers; on Windows when started as administrator).
- Script processes that do not belong to an AI program are hidden by default and can be shown with one click.
- Browser view and terminal view in one file, no dependencies, for Windows (x64) and Linux (x64, ARM64).
