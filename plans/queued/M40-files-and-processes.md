---
id: M40-files-and-processes
title: Files, paths, environment and processes
status: queued
priority: 40
summary: The os, path/filepath, io/fs, embed, os/exec, os/signal and syscall functions the Go by Example file and process programs use
---

# M40: Files, paths, environment and processes (draft)

Queued 2026-11-21 from the Go by Example run (M37 has the table).

## Goal
Make these examples build, translate and match `go run`: defer, panic,
reading-files, writing-files, file-paths, directories,
temporary-files-and-directories, environment-variables, embed-directive,
spawning-processes, execing-processes, signals.

Missing today:
- `os`: `TempDir`, `Mkdir`, `MkdirAll`, `RemoveAll`, `CreateTemp`,
  `MkdirTemp`, `ReadDir`, `Chdir`, `Setenv`, `Environ`, `File.Seek`,
  `File.Sync`; `io.SeekStart` etc.
- `path/filepath`: `Join`, `Dir`, `Base`, `Ext`, `IsAbs`, `Rel`,
  `WalkDir`; `io/fs` (`DirEntry`, `WalkDirFunc`).
- `embed` (`//go:embed` of files and directories into `string`,
  `[]byte`, `embed.FS`).
- `os/exec` (`Command`, `Output`, `StdinPipe`/`StdoutPipe`, `LookPath`),
  `syscall.Exec`, `os/signal.Notify` with `syscall.SIGINT`/`SIGTERM`.

## Open questions (resolve before activating)
- **Scope order:** os/filepath/io/fs first (pure libc, small); exec and
  signals later (need scheduler cooperation: `waitpid` without blocking
  a worker, signal delivery into a channel)?
- **`defer f.Close()` with an error result:** files already close on
  `Drop`; what does the translator do with the explicit `Close` error?
- **`WalkDir` callbacks:** a borrowed closure called during the walk:
  fits existing closure rules?
- **embed:** a compiler feature (directive, files read at compile time)
  rather than a library; is it in scope?
- **Pipes from exec:** owned reader/writer ends, closed on `Drop`;
  `Wait` after the pipes are read.

Tasks are written when this plan is activated, not before.
