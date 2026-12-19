---
name: redline
description: Use the redline CLI to request a human review of a Markdown file, leave line comments, or work through feedback received in Redline.
---

# Redline

Use the same file path throughout a review. Redline keeps comments outside the document. Piped Markdown is read-only.

## Ask the user to review a draft

Save the draft, then run `redline ask plan.md` and keep the command running. In Rex it tries to open a reviewer. If it prints an opening command, give that command to the user to run in another terminal.

Tell the user to press `c` to comment, `a` to approve or `R` to request changes, then `S` to submit. Read the review from stdout. Quitting the viewer does not submit. For a bounded wait, use `redline ask --timeout 9m plan.md`. A timeout leaves the decision pending.

## Work through feedback

- Run `redline list plan.md --json` for open threads and their IDs. An empty list can be `null`. Use `redline export plan.md` for the verdict and any comments whose text disappeared.
- Check the quote against the current file before editing. Lines can move. An empty `suggest` string proposes deletion. A missing `suggest` means no replacement was proposed.
- When asked to apply feedback, edit and verify each change, then run `redline resolve plan.md c1 'Added the rollback steps'`. Use the actual ID. Resolving only closes the thread.
- For a question or disagreement, use `redline reply plan.md c2 'Which versions should we support?'` to keep the thread open. Check the open threads again before reporting what remains.

## Leave a review

Use `redline blocks plan.md` to locate 1-based line ranges. Read the source for full text because block previews are truncated. Check existing comments before adding one.

```sh
redline add plan.md 12-15 '! The rollback step drops unsaved changes.'
redline add plan.md 20 '? Who owns the migration?'
```

Prefixes are `!!` blocker, `!` issue, `?` question, `~` nit and `+` praise. Agent comments are already marked sent. Use `redline export plan.md` to print the review. Use `--save` only when a separate review file is wanted.
