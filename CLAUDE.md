# Radare Repository

This is the working repository for the **Radare** industrial data reconciliation platform (Go backend + React webapp). This file is loaded automatically whenever a Claude Code session starts in this folder (or any subfolder of it).

All project knowledge (architecture, repo layout, dev workflow, database conventions, docs conventions, CI/CD, operational gotchas) lives in `AGENTS.md` — it's the single source of truth, shared with any other AI tool that reads that file directly. Claude Code doesn't read `AGENTS.md` natively, so we import it here:

@AGENTS.md

## Claude Code automatic memory

This folder already has persistent per-session memory (`~/.claude-personal/projects/-home-notNilton-Workspace-nilbyte-radare/memory/` on Linux, `~/.claude-personal/projects/C--Users-notNilton-Workspace-nilbyte-radare/memory/` on Windows), loaded automatically at the start of every conversation here — status of ongoing work, decisions and preferences, recent incidents. This is specific to Claude Code (no equivalent in other tools), so it doesn't belong in `AGENTS.md`. **Don't duplicate here what's already in memory**: this file and `AGENTS.md` cover what's structural and stable; anything dynamic (what's in progress, what broke this week) stays in memory only.
