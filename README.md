# <img src="redline.svg" width="36" alt=""> redline

Read and review Markdown in Rex. Comment on any part, and send the review to the coding agent in the next pane. The agent's edits and answers show up live.

Prose stays centered and grows with the pane, up to 92 columns at the default zoom. Mermaid graphs, ASCII drawings, tables, and long code blocks can use the space on both sides. The file tree and the outline keep their own columns on the left. The outline shows whenever the pane is wide enough for it and full-width prose, whatever the document holds.

## Install

```sh
./install.sh
```

It builds `~/.local/bin/redline`, copies `rex/redline.lua` to `~/.config/rex/`, and adds three lines to `init.lua` (the old file stays as `init.lua.before-redline`). Run it again after a change.

## Use

| In Rex             | What it does                             |
| ------------------ | ---------------------------------------- |
| `ctrl+j` `m`       | Choose a Markdown file to review         |
| `ctrl+j` `shift+m` | Open the Markdown file that changed last |

The command palette has these and more. Type "Markdown":

| Action                                | What it does                                                           |
| ------------------------------------- | ---------------------------------------------------------------------- |
| Review File in New Tab, or in Split   | Choose where it opens. Otherwise a wide pane splits, a narrow one gets a tab |
| Browse Folder                         | Open the folder you are in, with its files on the left                 |
| Review Changed Files                  | Open every file that changed since your last review, or since the last commit |
| Comment                               | Comment at the reviewer's cursor, or choose a file and a place         |
| Send Review to Agent                  | Send the comments an agent hasn't seen                                 |
| Export Review                         | Copy the open comments, or save them beside the file                   |

From a shell, run `redline FILE`, `redline DIR` or `redline --changed`.

The keys that matter. Press `?` for the rest.

| Key       | What it does                                                        |
| --------- | ------------------------------------------------------------------- |
| `+` / `-` | Narrow or widen the reading width. `0` resets it                     |
| `space`   | Read on. At the end of a section, mark it read and go to the next   |
| `enter`   | Open a link, or a drawing on the whole screen                       |
| `esc`     | Go back. So do `←` and `backspace`. `→` goes forward again          |
| `f`       | Browse the folder. Press it again to hide it                        |
| `T`       | Choose a look: four themes, spotlight, smooth scrolling             |
| `z`       | Spotlight: dim all but what you are reading                         |
| `c`       | Comment. Start with `!!` blocker, `!` issue, `?` question, `~` nit, `+` praise |
| `s`       | Suggest a replacement                                               |
| `S`       | Send the review to an agent                                         |
| `D`       | See what changed since your last review, word by word               |
| `a` `R`   | Approve this version, or request changes                            |

Use the plain keys inside the preview (`=` works like `+`). They set the reading width, and your preference carries across files and restarts. Text size belongs to your terminal: zoom it there (⌘+ and ⌘− in Rex), and the page reflows to the new size.

## Folders

`redline DIR` opens a folder. Its Markdown files are on the left as a tree, and the newest one is beside it. In any file, `f` brings the tree up.

- `j` `k` move. Each file shows as you pass it, but it counts as opened only when you press `enter`. So passing over a file doesn't mark it as reviewed.
- `l` and `h` open and close folders. `h` on a file goes up to its folder.
- `/` filters by name and path. `esc` clears the filter, then goes back to the text.
- After `enter`, `esc` in the text goes back to the file you read before.
- On the right of each file: `•` changed since your last review, `●2` open comments, `✓` approved, and how new it is.
- A wide pane keeps the tree beside the text. In a narrow one it lies over the text and closes once you choose.
- New files show up within a few seconds.

## Diagrams

Mermaid flowcharts, sequence, state, class and entity diagrams, pies and mind maps are drawn to fit the pane. Other kinds show as text. One that can't fit fades at the edge: `enter` opens it on the whole screen, where `h` `j` `k` `l` move around and `r` turns it.

In a code block without a language, or marked `text`, drawings made of `+--+` or `┌──┐` get real lines, arrows and colors. A box with a crooked side is straightened. Folder trees are colored too.

## For agents

`redline ask FILE` opens the file for review, waits, and prints the review. To have an agent do this, add a line such as this to its instructions:

> When you write a plan or design doc, run `redline ask FILE` and work through the review it prints.

`redline --help` lists the commands to read, answer and resolve comments.

## How it works

- Comments stick to the text, not to line numbers. If the text is edited, the comment follows the closest match and says so. If the text is gone, the comment says that too.
- Reviews are stored in `~/.local/state/redline`, one file per document. Your documents are never changed.
- A review is only sent to a pane that runs a known agent (the list is at the top of `internal/rex/agents.lua`). An agent that is waiting for an answer is refused, because Enter could approve what it asks.
- When an agent changes a file you have open in the background, Rex marks the tab.

| Folder             | Holds                                         |
| ------------------ | --------------------------------------------- |
| `internal/mdparse` | Markdown parser that knows each block's lines |
| `internal/review`  | Comments, anchoring, diffs, checks, export    |
| `internal/diagram` | Drawing Mermaid and ASCII diagrams            |
| `internal/tui`     | The reviewer, and how it draws on the terminal |
| `internal/rex`     | Finding agents and sending to them            |
| `rex`              | The Rex actions                               |

`go test ./...` runs everything. The Rex test starts a private server and leaves your sessions alone.
