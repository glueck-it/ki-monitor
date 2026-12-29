# Changelog

## 1.2.1 (2026-12-29)

- Program rows: color now relates to all cores of the machine (yellow from 50 %, red from 90 %) instead of a single core. The combined
  CPU history on top follows the same rule.
- Program rows: full height is the peak of the row, at least one core, so the history stays readable above one core.

## 1.2.0 (2026-12-29)

- New browser view. A strip on top shows how many cores and how much memory are in use, and by which program.
- One row per AI program replaces the cards. All rows share one time axis covering the last 150 measurements (5 minutes by default).
- Next to the strips: CPU and network history of all AI programs combined. The network part counts only traffic that leaves the machine.
- The switch between "Prozesse" and "Netzwerk" is now at the top and also changes the program rows: the network tab shows the data rate
  per program, or the number of open connections where the system does not release traffic volumes.
- CPU per program is shown as the number of cores in use (10.05 instead of 1,005 %), also in the terminal view. Processes keep percent of one core.
- Color now stands for load only: yellow and red mark programs and processes that keep cores busy.
- Model names no longer include the part number and the `.gguf` extension.
- Fixed: the tooltip wrapped at the right edge of the window.

## 1.1.0 (2026-12-29)

- Recognizes more local model servers and apps: Strata, RustingStrata, Jan, GPT4All, AnythingLLM, Cherry Studio, Msty, LocalAI,
  Lemonade, llamafile, llama-swap, mistral.rs, SGLang, TextGen, TabbyAPI, RamaLama, LiteLLM, Foundry Local, Docker Model Runner,
  and the headless LM Studio daemon.
- An unknown program that is started with a GGUF model file now gets its own card, named after the program.
- Shows the loaded model for these programs as well.
- Fixed: KoboldCpp was not recognized under its Linux download name (`koboldcpp-linux-x64`).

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
