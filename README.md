# <img src="redline.svg" width="36" alt=""> Redline

Read and review Markdown in your terminal. Leave comments on a plan, suggest edits, and see what changed when the next draft arrives. Redline keeps the review separate from the document.

Use it in a standalone terminal or send feedback directly to a coding agent in [Rex](#rex-integration).

![A coding agent asks for a review of its plan. You comment, suggest an edit and send. The agent updates the plan, you read what changed and approve.](demo/redline.gif)

## Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/fouadmen/redline/master/install.sh | sh
redline README.md
```

This installs one program, about 7 MB, in `~/.local/bin`. It runs on macOS 13 or later and on Linux, on Intel and ARM chips. If you use Rex, it also [adds the Rex actions](#rex-integration). Run it again to update.

Press `?` for help and `q` to quit.

```sh
redline                   # Browse Markdown in the current folder
redline docs/             # Browse a folder
redline plan.md           # Review one file
redline --changed         # Find files changed since review, or unreviewed Git changes
pbpaste | redline         # Read the macOS clipboard
redline < notes.md        # Read from standard input
redline print plan.md     # Print it, for a pipe or a script
```

Piped text and reading progress stay in memory. You can search, copy text, switch to source view, and follow heading or web links. Open a file by name to leave a review, edit it, or follow file links.

### Other ways to install

With Homebrew:

```sh
brew tap fouadmen/redline https://github.com/fouadmen/redline
brew install fouadmen/redline/redline
```

From source, with Go 1.27.4 or later:

```sh
git clone https://github.com/fouadmen/redline.git
cd redline
./install.sh --build
```

## Review a document

1. Move between blocks with `j` and `k`. Use `J` or `K` to extend a selection.
2. Press `c` to comment or `s` to suggest replacement text. Prefix a comment with `!!` for a blocker, `!` for an issue, `?` for a question, `~` for a nit, or `+` for praise.
3. Press `Y` to copy the review or `E` to save it beside the document. Clipboard copying requires a terminal that allows OSC 52.
4. When the document changes, press `D` for a word-by-word diff. Press `a` to approve or `R` to request changes.

Redline reloads edits while you read. Comments follow the quoted text as it moves. If the text disappears, Redline flags the comment. Reviews can contain excerpts and full document snapshots. They live in `$XDG_STATE_HOME/redline`, which defaults to `~/.local/state/redline`.

## Read and navigate

| Keys | Action |
| --- | --- |
| `Space` | Scroll, mark a finished section read, and jump to the next unread section |
| `/`, `n`, `N` | Search and move between matches |
| `o`, `[`, `]` | Open the outline or jump between headings |
| `Enter`, `Esc` | Open a link or diagram, then go back |
| `Enter`, `Z` | Fold a section or a details box, or fold them all |
| `p` | Peek at a link or a footnote without leaving the page |
| `y` | Copy the text under the cursor, or only the code of a listing |
| `v` | Toggle Markdown source |
| `+`, `-`, `0` | Narrow, widen, or reset the reading column |
| `T`, `z` | Choose a theme or dim everything except the current block |
| `f`, `F` | Toggle the file tree, or find text in all its files |
| `P` | Present the file, one section or slide at a time. `---` splits slides |
| `B` | List the files that link to this one |
| `:` | Find an action by name |
| `C`, `L` | List comments or document problems |

In the file tree, move with `j` and `k`, expand or collapse folders with `l` and `h`, and filter paths with `/`. Previewing a file leaves its review history untouched. Press `Enter` to open it.

## What it understands

- **CommonMark 0.31.2 and GitHub Flavored Markdown.** The tests run every example of both specs.
- **Footnotes, definition lists, task lists, emoji names**, `==marked==` and `++inserted++` text, `x^2^`, `[[wiki links]]`, `[TOC]` and `{#custom-ids}`.
- **Callouts** from GitHub, Obsidian, Docusaurus, VitePress, Quarto and MkDocs. The ones that fold do fold.
- **HTML**: `<details>`, tables, lists, headings, centered blocks, `<kbd>`, `<sub>`, `<mark>` and more read as part of the page. Comments stay hidden. Press `v` to see them.
- **MDX**, in `.mdx` files: callouts, tabs, steps, cards and accordions from the common documentation kits, values such as `{frontmatter.title}`, and imports folded to one line. Redline never runs the code.
- **TeX math**, as `$x^2$`, `$$` blocks and `math` listings: fractions, roots, sums, matrices, aligned equations and chemistry. A formula Redline can't draw faithfully shows as its source.
- **Listings** in more than 40 languages, with titles, line numbers, marked lines and `[!code ++]` changes. CSV and TSV listings show as tables.

Large files open at once: a 50 MB file shows its first page in under a tenth of a second. Redline reads only the pages around you and leaves the rest on disk, so a 20 MB file needs about 10 MB of memory.

Press `Enter` on a table to open it on the whole screen. Move between cells with `h j k l`, sort by a column with `s`, and copy a cell with `y`.

Redline renders ASCII drawings, Graphviz graphs (`dot` listings) and Mermaid diagrams: flowcharts, sequence, state, class and entity diagrams, mind maps, git graphs, kanban boards, block, requirement, C4 and architecture diagrams, Gantt charts, timelines, journeys, and pie, bar, line, quadrant, radar, Sankey, treemap and packet charts. Other Mermaid diagrams appear as source. Open a drawing with `Enter`, pan with `h j k l`, and turn a graph sideways with `r`.

## Images

Put an image in its own paragraph or list item, for example `![Checkout](diagrams/checkout.svg)` or `<img src="checkout.png" width="400">`. Use a relative path inside the Markdown file’s folder or a subfolder.

Rex, Kitty and Ghostty show the picture itself. Other terminals show it as a color mosaic. Press `Enter` to open it in your image viewer. SVG needs `rsvg-convert` on your `PATH` (on macOS, run `brew install librsvg`).

Redline reads pictures a few screens ahead, hands each one to the terminal once, and then only moves it, so pictures stay in place while you scroll, resize or open a menu. The terminal keeps about 64 MB of them at most. When a picture’s file changes, the new version replaces the old one by itself.

Redline shows alt text for remote, missing, broken or oversized images, and never downloads images. Source and diff views stay text-only, and so do slides.

## Rex integration

The [install script](#quick-start) sets up Rex when the `rex` command is on your `PATH`. It puts `redline.lua` in your Rex config directory, adds the bindings to `init.lua`, and reloads Rex. The first time, it saves your old file as `init.lua.before-redline`. The actions run `~/.local/bin/redline`, so use the script even if you have the Homebrew version.

- Press `Ctrl+J` then `m` to choose a file, or `Ctrl+J` then `Shift+M` for the most recently changed file.
- Search the command palette for **Markdown** to open a tab or split, browse a folder, or review changed files.
- Press `S` in Redline to send feedback to a [recognized coding agent](internal/rex/agents.lua). Redline avoids sending input to an agent waiting for confirmation.

### Open files from Claude Code

Claude Code shows raw Markdown when you click a file in a reply. A Claude Code mod can open the file in Redline instead, in a split beside the chat. Redline doesn’t include this mod, but you can ask Claude Code to write it:

```text
Make a mod that opens Markdown files in Redline. When I click a link or a path
to a Markdown file in a reply, run this with the file's absolute path:

    rex do redline_split -b "$REX_BLOCK" file=/path/to/plan.md

Keep one Redline split open at a time. Leave every other link alone, and change
nothing outside Rex. Install the mod for all my sessions.
```

Run `/reload-plugins` in sessions that are already open. Then click a file, comment on it, and press `S` to send the review back to Claude Code.

The mod needs Rex, the actions from the install script, and Claude Code’s fullscreen view (`"tui": "fullscreen"` in its settings), where it receives clicks.

## Scripts and coding agents

```sh
redline lint README.md         # Check for issues such as broken links
redline print plan.md --plain  # Print without colors. --width and --theme also work
redline list plan.md --json    # Read open comments
redline ask plan.md            # Wait for a review and print it
```

In Rex, `ask` tries to open the document automatically. Otherwise, open the same file in another terminal. Add feedback or a decision and press `S` to return the review to the waiting command.

Run `redline --help` for the full command list. Use `redline skill show` to read the [agent guide](.skills/redline/SKILL.md) shipped with your binary.

Inside a Git repository, `redline skill setup` adds a short instruction to run `redline skill show` in `.agents/skills/redline/` (Codex, OpenCode and Pi) and `.claude/skills/redline/` (Claude Code). The agent needs `redline` on its `PATH`. Setup leaves account settings alone.

```sh
redline skill setup --dry-run       # Preview the paths
redline skill setup --agent codex   # Use only the shared .agents folder
redline skill status                # Check both locations
redline skill remove                # Keep edited files
```

## Development

Run `go vet ./...` and `go test ./...`. The Rex integration test starts a private server and skips when Rex is unavailable.

To lint the staged project before each commit, install `golangci-lint` v2 and enable the hook once per clone.

```sh
git config --local core.hooksPath .githooks
```

`./release.sh v1.2.3` tests the last commit and builds the downloads for macOS and Linux in `dist/`. Add `--publish` to release them on GitHub and update the Homebrew formula.
