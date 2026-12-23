# redline

Read and review Markdown in Rex, then send the review to the coding agent beside it. Written in Go, with no TUI framework.

## Principles

1. **First principles, solid primitives.** Build only on what the terminal, the OS and Rex really support. If a feature has to guess (the terminal's font, colors, pixel sizes) or relies on an unsupported path, don't build it.
2. **Never build on a wrong design.** When a bug sits on a design that fights the platform, say so before fixing anything. Propose deleting it or redesigning it.
3. **Small and always correct beats big and sometimes wrong.** Delete rather than patch.
4. **Fast.** Under 5 ms from a key press to the frame. Heavy work (file walks, tree builds, link checks) runs in background jobs, off the main loop.
5. **Calm to read.** Prose is centered at a comfortable width. Nothing jumps or moves on its own.

## How to work

1. **Read first.** Read the code a change touches end to end, and grep every caller, before editing.
2. **Find the root cause.** If it is a wrong design, stop and say so (principle 2).
3. **Fix the whole class.** List the variants: pane widths, file tree on or off, themes, read, source and diff views. Say which ones you covered and which you skipped.
4. **Verify.**
   - `go vet ./... && go test ./...`. `TestRex` starts a private Rex server, and skips when `rex` isn't installed.
   - `go test ./internal/tui -run xxx -bench 'Key$|ScrollFrame|FolderMove'`. Keys must stay under 5 ms.
   - For anything visible, look at it. Render `view(m)` in a throwaway test, on a real document at the real pane size. Delete the throwaway test afterwards.
5. **Install.** `./install.sh --build` builds this checkout into `~/.local/bin` and reloads the Rex actions. A reviewer that is already running keeps the old program until it restarts.
6. **Keep the README true** whenever behavior changes.
7. **Commit and push automatically** after each verified change.
8. **Release** only when asked. `./release.sh v1.2.3` builds and checks the downloads. `--publish` makes them public.

## Tests

- Every behavior change comes with a test that fails without it.
- TUI tests act like a user: `open(t, src)`, `press(m, keys...)`, `view(m)`.
- Layout tests sweep every pane width (`TestArrange`). Keep them sweeping.
- Fuzz tests: `FuzzMermaid`, `FuzzASCII`, `FuzzCoverage`.

## Writing

Use plain words and short sentences in code comments, screen text and the README. Screen text says what happens, not how it is built.
