-- Markdown review for Rex. Opens the redline program beside the pane you are
-- in. If that pane runs a coding agent, the review goes back to it.
--
--   redline          choose a file, or pass file=PATH
--   redline_tab      the same, always in a new tab
--   redline_split    the same, always in a split
--   redline_latest   the file that changed last
--   redline_folder   the folder you are in, with its files on the left
--   redline_changed  every file that changed since your last review
--   redline_comment  comment without leaving the pane you are in
--   redline_send     send the new comments to an agent
--   redline_export   copy a review, or save it as a file
--
-- install.sh copies this file to Rex's configuration directory. init.lua loads
-- it with require("redline").

local T = "com.superlogical.terminal"
local BIN = os.getenv("HOME") .. "/.local/bin/redline"

-- Below this width, half a pane is too narrow to read in, so use a tab.
local SPLIT_COLUMNS = 150

-- Where the program in the current pane works.
local function directory(ctx)
  if ctx.server then
    error("redline works in sessions on this machine only", 0)
  end
  local p = ctx.block_id and rex.block.call(T, "process", { block_id = ctx.block_id })
  return p and (p.foreground and p.foreground.cwd or p.home) or os.getenv("HOME")
end

local function run(argv, dir)
  local r, err = rex.exec(argv, { cwd = dir, timeout = 10 })
  if not r then error(err, 0) end
  if not r.ok then error(r.stderr ~= "" and r.stderr or argv[1] .. " failed", 0) end
  return r.stdout
end

local function docs(dir)
  local list, err = rex.json.decode(run({ BIN, "docs", dir }, dir))
  if not list then error(err, 0) end
  return list
end

-- The reviewer running in a pane: its file and the lines its cursor is on.
local function reviewer_in(block_id)
  local p = rex.block.call(T, "process", { block_id = block_id })
  if not (p and p.foreground and p.foreground.name == "redline") then return end
  local found = { block_id = block_id }
  local s = rex.block.call(T, "program_status", { block_id = block_id })
  for _, r in ipairs(s and s.records or {}) do
    if r.app == "redline" then found.file = r.title end
    if r.id == "cursor" then found.lines = r.msg end
  end
  return found.file and found
end

-- The reviewer you are in, or else one in this session. With file, only one
-- that shows that file.
local function reviewer(ctx, file)
  local first = ctx.block_id and reviewer_in(ctx.block_id)
  if first and (not file or first.file == file) then return first end
  local list = rex.session.list_blocks{}
  for _, b in ipairs(list and list.blocks or {}) do
    local r = b.creator_name == T and reviewer_in(b.block_id)
    if r and (not file or r.file == file) then return r end
  end
end

-- Opens a pane with the reviewer. argv is what follows the program's name.
local function spawn(ctx, dir, argv, where, label)
  local command = { BIN }
  -- Reviews go back to the pane this was opened from, but not to a reviewer.
  if ctx.block_id and not reviewer_in(ctx.block_id) then
    command = { BIN, "--agent", ctx.block_id }
  end
  for _, a in ipairs(argv) do command[#command + 1] = a end
  local layout = rex.layout.block{
    flavor = T .. ".shell",
    options = { command = command, cwd = dir },
  }
  if not where then
    local size = ctx.block_id and rex.block.call(T, "size", { block_id = ctx.block_id })
    where = size and size.columns >= SPLIT_COLUMNS and "split" or "tab"
  end
  local res, err
  if where == "split" and ctx.block_id then
    res, err = rex.session.new_split{ anchor_id = ctx.block_id, direction = "horizontal",
      side = "after", focus = true, layout = layout }
  else
    res, err = rex.session.new_window{ layout = layout, window_label = label }
  end
  if err then error(err, 0) end
  return res.block_ids and res.block_ids[1]
end

local function realpath(file, dir)
  return (run({ "realpath", file }, dir):gsub("\n$", ""))
end

local function open(ctx, dir, file, where)
  file = realpath(file, dir)
  local r = reviewer(ctx, file)
  if r then
    local _, err = rex.session.focus_block{ block_id = r.block_id }
    if err then error(err, 0) end
    return { block_id = r.block_id, file = file }
  end
  return { block_id = spawn(ctx, dir, { file }, where, file:match("[^/]*$")), file = file }
end

-- The result of a prompt, or nil if you closed it.
local function answer(value, why, detail)
  if value ~= nil then return value end
  if why == "cancelled" or why == "timeout" then return nil end
  error("can't ask here: " .. (detail or why), 0)
end

-- Lets you choose a file. keep says which to offer.
local function choose_file(dir, title, keep, none)
  local list = docs(dir)
  local items, seen, names = {}, {}, {}
  for _, d in ipairs(list.docs or {}) do names[d.path] = d.name end
  local function add(d, icon)
    if seen[d.path] or #items == 2000 or (keep and not keep(d)) then return end
    seen[d.path] = true
    local detail = d.age
    if d.approved then detail = "✓ approved · " .. detail end
    if d.open > 0 then detail = "● " .. d.open .. " open · " .. detail end
    items[#items + 1] = { id = d.path, title = names[d.path] or d.name, detail = detail, icon = icon }
  end
  -- Unfinished reviews come first, wherever they are.
  for _, d in ipairs(list.pending or {}) do add(d, "star") end
  for _, d in ipairs(list.docs or {}) do add(d, "document") end
  if #items == 0 then error(none or "no Markdown files in " .. dir, 0) end
  return answer(rex.ui.pick{ title = title, placeholder = "Filter files", items = items })
end

-- The file an action is about: the one given, the one under review, or ask.
local function subject(ctx, args, dir, title, keep, none)
  if args.file then return realpath(args.file, dir) end
  local r = reviewer(ctx)
  if r then return r.file, r.lines end
  return choose_file(dir, title, keep, none)
end

for _, v in ipairs{
  { "redline", "Markdown: Review File…", nil },
  { "redline_tab", "Markdown: Review File in New Tab…", "tab" },
  { "redline_split", "Markdown: Review File in Split…", "split" },
} do
  rex.action{
    name        = v[1],
    title       = v[2],
    description = "Choose a Markdown file, comment on it, and send the review to an agent.",
    category    = "Markdown",
    keywords    = "redline comment plan doc",
    args        = { file = "string?", where = "string?" },
    run         = function(ctx, args)
      local dir = directory(ctx)
      local file = args.file or choose_file(dir, "Review Markdown")
      if file then return open(ctx, dir, file, args.where or v[3]) end
    end,
  }
end

rex.action{
  name        = "redline_latest",
  title       = "Markdown: Review Latest File",
  description = "Open the Markdown file that changed last, such as the plan an agent just wrote.",
  category    = "Markdown",
  keywords    = "redline comment plan doc last newest",
  args        = { where = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    local newest = (docs(dir).docs or {})[1]
    if not newest then error("no Markdown files in " .. dir, 0) end
    return open(ctx, dir, newest.path, args.where)
  end,
}

rex.action{
  name        = "redline_folder",
  title       = "Markdown: Browse Folder",
  description = "Open the folder you are in: its Markdown files on the left, the newest one beside them.",
  category    = "Markdown",
  keywords    = "redline files tree explorer directory",
  args        = { dir = "string?", where = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    if args.dir then dir = realpath(args.dir, dir) end
    if not (docs(dir).docs or {})[1] then error("no Markdown files in " .. dir, 0) end
    return { block_id = spawn(ctx, dir, { dir }, args.where, dir:match("[^/]*$") .. "/") }
  end,
}

rex.action{
  name        = "redline_changed",
  title       = "Markdown: Review Changed Files",
  description = "Open every Markdown file that changed since your last review. Tab goes to the next one.",
  category    = "Markdown",
  keywords    = "redline diff git modified",
  args        = { where = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    local n = 0
    for _, d in ipairs(docs(dir).docs or {}) do
      if d.changed then n = n + 1 end
    end
    if n == 0 then error("no Markdown files changed since your last review", 0) end
    return { block_id = spawn(ctx, dir, { "--changed", dir }, args.where, "Changed docs"), files = n }
  end,
}

rex.action{
  name        = "redline_comment",
  title       = "Markdown: Comment…",
  description = "Comment on the line under the reviewer's cursor, or choose a place in a file.",
  category    = "Markdown",
  keywords    = "redline note feedback",
  args        = { file = "string?", lines = "string?", text = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    local file, lines = subject(ctx, args, dir, "Comment on")
    if not file then return end
    lines = args.lines or lines
    if not lines then
      local items = {}
      for _, b in ipairs((rex.json.decode(run({ BIN, "blocks", file }, dir)) or {}).blocks or {}) do
        if #items < 2000 then
          items[#items + 1] = { id = b.lines, title = b.text ~= "" and b.text or b.kind,
            detail = b.kind .. " · " .. b.lines:match("%d+") }
        end
      end
      if #items == 0 then error("that file is empty", 0) end
      lines = answer(rex.ui.pick{ title = "Comment on which part?", placeholder = "Filter", items = items })
      if not lines then return end
    end
    local from, to = lines:match("^(%d+)%-?(%d*)$")
    local at = (to == "" or from == to) and "line " .. tostring(from) or "lines " .. lines
    local text = args.text or answer(rex.ui.input{ title = "Comment on " .. file:match("[^/]*$") .. ", " .. at,
      placeholder = "!! blocker  ! issue  ? question  ~ nit  + praise", confirm = "Add comment" })
    if not text or text:match("^%s*$") then return end
    local r, err = rex.exec({ BIN, "add", file, lines, text }, { cwd = dir, timeout = 10, env = { REDLINE_AUTHOR = "you" } })
    if not r then error(err, 0) end
    if not r.ok then error(r.stderr, 0) end
    return { id = r.stdout:match("^c%d+"), file = file, lines = lines }
  end,
}

rex.action{
  name        = "redline_send",
  title       = "Markdown: Send Review to Agent…",
  description = "Send the comments an agent hasn't seen yet.",
  category    = "Markdown",
  keywords    = "redline submit claude codex",
  args        = { file = "string?", to = "string?", note = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    local file = subject(ctx, args, dir, "Send which review?", function(d) return d.unsent > 0 end,
      "there are no new comments to send")
    if not file then return end
    local to, name = args.to, "the agent"
    if not to then
      local here, items = {}, {}
      for _, a in ipairs((rex.json.decode(run({ BIN, "agents" }, dir)) or {}).agents or {}) do
        if a.session == ctx.session_id then here[#here + 1] = a end
        items[#items + 1] = { id = a.block, title = a.app .. (a.title ~= "" and " · " .. a.title or ""),
          subtitle = a.label, detail = a.state, icon = "terminal" }
      end
      if #items == 0 then error("no agent is running in Rex", 0) end
      if #here == 1 then
        to, name = here[1].block, here[1].app
      else
        to = answer(rex.ui.pick{ title = "Send the review to", placeholder = "Filter agents", items = items })
        if not to then return end
      end
    end
    -- Asking for a note is also the moment to change your mind.
    local note = args.note or answer(rex.ui.input{ title = "Send the review of " .. file:match("[^/]*$") .. " to " .. name,
      placeholder = "Add a note, or leave this empty", confirm = "Send" })
    if not note then return end
    return { message = (run({ BIN, "send", file, "--to", to, "--note", note }, dir):gsub("\n$", "")) }
  end,
}

-- Copies text with whatever this machine has.
local function copy(text, dir)
  for _, argv in ipairs{ { "pbcopy" }, { "wl-copy" }, { "xclip", "-selection", "clipboard" } } do
    -- Without a UTF-8 locale, pbcopy mangles anything that isn't ASCII.
    local r = rex.exec(argv, { cwd = dir, stdin = text, timeout = 5, env = { LC_CTYPE = "UTF-8" } })
    if r and r.ok then return end
  end
  error("no program to copy with. Save it as a file instead", 0)
end

rex.action{
  name        = "redline_export",
  title       = "Markdown: Export Review…",
  description = "Copy the open comments, or save them beside the file.",
  category    = "Markdown",
  keywords    = "redline copy save clipboard",
  args        = { file = "string?", to = "string?" },
  run         = function(ctx, args)
    local dir = directory(ctx)
    local file = subject(ctx, args, dir, "Export which review?", function(d) return d.open > 0 end,
      "there are no open comments to export")
    if not file then return end
    local to = args.to or answer(rex.ui.pick{ title = "Export the review", items = {
      { id = "clipboard", title = "Copy to the clipboard", icon = "document" },
      { id = "file", title = "Save as a file", subtitle = file:match("^(.*)/"), icon = "folder" },
    } })
    if not to then return end
    if to == "file" then
      return { saved = (run({ BIN, "export", file, "--save" }, dir):gsub("\n$", "")) }
    elseif to ~= "clipboard" then
      error('to must be "clipboard" or "file"', 0)
    end
    local text = run({ BIN, "export", file }, dir)
    copy(text, dir)
    return { copied = #text }
  end,
}

-- Bring open reviewers back after a restart.
rex.set("resume.trust.redline", {
  command = { "redline", rex.match.any },
  flags   = { ["--agent"] = { "drop", values = 1 }, ["--changed"] = "keep" },
  detect  = true,
})
