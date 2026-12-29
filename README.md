# KI-Monitor — see what Claude Code, Codex, Copilot and Ollama run on your machine

**English** · [Deutsch](README.de.md)

[![Release](https://img.shields.io/github/v/release/glueck-it/ki-monitor)](https://github.com/glueck-it/ki-monitor/releases)
[![Tests](https://github.com/glueck-it/ki-monitor/actions/workflows/test.yml/badge.svg)](https://github.com/glueck-it/ki-monitor/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

KI-Monitor is a process and network monitor for AI coding agents and local LLM servers on Windows and Linux ("KI" is German for AI).
It shows which AI programs are running, which processes they start, how much CPU and memory those use, and which servers and databases
they are connected to. It is a single file of about 7 MB with no installation and no dependencies, and it runs without administrator rights.

The user interface is in German. This is a condensed version of [README.de.md](README.de.md).

![KI-Monitor, process view: cores and memory in use on top, one row per AI program with its CPU history, below them the process tree of Claude Code](assets/ki-monitor-processes.png)

## Quick start

Download the file for your system from the [releases page](https://github.com/glueck-it/ki-monitor/releases) and start it.

| System | File |
|---|---|
| Windows (x64) | `ki-monitor-windows-amd64.exe` |
| Linux (x64) | `ki-monitor-linux-amd64` |
| Linux (ARM64) | `ki-monitor-linux-arm64` |

```bash
sha256sum -c --ignore-missing SHA256SUMS.txt
chmod +x ki-monitor-linux-amd64
./ki-monitor-linux-amd64
```

The browser view opens by default; on a Linux server without a desktop you get the terminal view. The Windows file is not signed, so Windows
may show a warning on first start. Compare the checksum with `Get-FileHash .\ki-monitor-windows-amd64.exe`.

To stop it, use the button "Monitor beenden" in the browser, `Ctrl+C`, or `q` in the terminal view. Closing the browser tab is not enough.

| Option | Effect |
|---|---|
| `-konsole` | terminal view; plain text once when piped |
| `-web` | force the browser view |
| `-port 8777` | fixed port for the browser view, e.g. for an SSH tunnel |
| `-intervall 5s` | time between measurements (default 2s) |
| `-version` | version, product page and license |

Remote server: run `./ki-monitor-linux-amd64 -web -port 8777` there, `ssh -L 8777:127.0.0.1:8777 <server>` on your machine, then open the
printed address.

## What it shows

Under full load in dark mode: a local model and Claude Code use most of the 24 cores.

![KI-Monitor in dark mode under full load: 24 of 24 cores in use, most of them by the Strata model server and Claude Code](assets/ki-monitor-dark-load.png)

- **AI programs and their descendants:** Claude Code, Claude Desktop, Codex, ChatGPT, Copilot, Gemini, Antigravity, Cursor, Windsurf, Kiro,
  VS Code, OpenCode and Aider.
- **Local models:** Ollama, Strata, RustingStrata, llama.cpp, LM Studio, Jan, GPT4All, AnythingLLM, Cherry Studio, Msty, KoboldCpp, LocalAI,
  Lemonade, llamafile, llama-swap, mistral.rs, vLLM, SGLang, TextGen, TabbyAPI, RamaLama, LiteLLM, Foundry Local, Docker Model Runner,
  Open WebUI and ComfyUI. Any other program started with a GGUF model file appears under its own name.
- **Form:** CLI, desktop app, editor, model server, or the program it is embedded in. "Claude Code (VS Code)" is the extension,
  "Claude Code (CLI)" the command in a terminal.
- **Cores and memory in use:** two strips on top, divided by program, with the CPU and network history of all AI programs combined next to them.
- **One row per program** with the number of cores it keeps busy and its history over the last 150 measurements (5 minutes by default), all on the same time axis.
- **CPU per process:** 100 % means one core is fully used. Processes turn yellow at 50 % and red at 90 %; a program row turns yellow above one core.
- **Network targets:** service, operator (Anthropic, Google, Microsoft, GitHub, Cloudflare, Fastly) or the peer process on the same machine.
- **Databases:** recognized by program, or by the usual port and then marked as a guess ("vermutlich", "?").
- **Scripts without AI** (Node.js, PHP, Python, PowerShell, Bash and others) are hidden until you tick "Skripte ohne KI" or press `a`.

### Network tab

The "Netzwerk" tab turns the view around: one row per target, with the processes that talk to it, open and recently closed connections and a
history. The program rows switch to the network as well: data rate where the system releases it, otherwise the number of open connections.
Clicking the network column of a process opens the tab filtered to that process.

![KI-Monitor, network tab: connections of Claude Code grouped by target](assets/ki-monitor-network.png)

The tab covers the processes KI-Monitor tracks (AI programs and what they start, scripts, databases), not every program on the machine.

**Traffic volume:** on Linux it is normally available without root for every connection KI-Monitor can read on the machine itself, but not for
containers. Windows only releases these numbers to administrators. If you need them there, compare the checksum first and start KI-Monitor as
administrator; it then turns on the system's byte counter for each connection and leaves opening the browser to you, so that the browser does not
inherit the rights. The **content** of connections is not read.

## Limits and security

- It observes, it does not protect: nothing is blocked and no alarm is raised.
- TCP only. HTTP/3 and DNS over UDP do not appear, nor do connections or processes that live shorter than the measuring interval. An empty
  list does not prove that nothing was transferred.
- The operator is the owner of the address range. Behind a cloud or CDN address, the service may belong to someone else.
- **Command lines are shown without masking secrets.** They can contain passwords or prompts, including those of other users on
  Linux and, when run as administrator, on Windows. Keep that in mind before sharing your screen.
- The browser view listens on 127.0.0.1 only and requires the key from the address, which changes with every start.
- KI-Monitor writes nothing to disk and transmits no measurements; history is kept in memory only and is gone when you quit. The one exception to staying local: when you open the details of a process or a
  target, it asks your configured DNS server for the names of the remote addresses.
- Without administrator or root rights, command lines (Windows) and connections (Linux) of other users cannot be read; they are marked as such.
- If a shell between the AI program and a script ended before KI-Monitor was started, the origin is lost. The script is then listed under
  "Skripte ohne KI", which is hidden by default; other programs are missing.
- Windows cannot see into WSL or Docker; run the Linux file there.

## Build

Go 1.26 or later, standard library only: `go build .`, or `.\build.ps1` for all platforms. New AI programs, languages and databases go into
the tables in [classify.go](classify.go).

## Related projects and training

- **[KI-Monitor product page](https://dozent.net/produkte/ki-monitor)** (German)
- **[ollama-top](https://github.com/glueck-it/ollama-top)** — token rates, GPU load and several Ollama instances in the terminal.
- **[Seminar: PHP development with AI agents](https://dozent.net/seminare/ki/coding-agenten/professionelle-softwareentwicklung-mit-ki-agenten)** and
  **[programming with local AI](https://dozent.net/seminare/ki/lokale-ki/lokale-ki-programmieren)** (training, in German)

## License

MIT License, Copyright (c) 2026 Frank Glück (Glück IT) — see [LICENSE](LICENSE). The program files contain the Go runtime and standard library;
their license is attached to each release as `LICENSE-GO.txt`. KI-Monitor is an independent project and does not come from the makers of the
programs it shows. Product names belong to their respective owners.

## About the author

Built and maintained by **Frank Glück** ([Glück IT](https://dozent.net)) — consultant, developer and trainer for databases, programming
languages and AI-assisted development. I also build [Inside Filings](https://inside-filings.com/news).

[Impressum (legal notice)](https://dozent.net/informationen/impressum)
