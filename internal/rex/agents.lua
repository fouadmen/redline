-- Finds coding agents in Rex terminals, and sends text to one.
-- Run by the redline binary with "rex do". rex.args.to names the block to
-- send rex.args.text to. Without it, the script returns the list of agents.
local T = "com.superlogical.terminal"

local known = {}
for name in ("claude claude-code codex opencode agy antigravity gemini cursor-agent copilot amp aider goose crush pi droid qwen kiro hermes"):gmatch("%S+") do
  known[name] = true
end

-- The agent in a terminal, or nil. A shell must never count as one: text sent
-- to a shell would run.
local function agent(session_id, block_id)
  local at = { session_id = session_id, block_id = block_id }
  local proc = rex.block.call(T, "process", at)
  local fg = proc and proc.foreground
  if not fg then return nil end
  local status = rex.block.call(T, "program_status", at)
  local app, state
  for _, r in ipairs(status and status.records or {}) do
    if known[r.effective_app or r.app or ""] and r.owner and r.owner.pid == fg.pid then
      app = app or r.effective_app or r.app
    end
    if r.state == "blocked" then state = "blocked" end
    if not r.id then state = state or r.state end
  end
  for _, name in ipairs{ fg.name or "", fg.argv0 or "", fg.path or "" } do
    name = name:match("[^/]*$")
    if not app and known[name] then app = name end
  end
  if not app then return nil end
  local title = rex.block.call(T, "title", at)
  return { block = block_id, session = session_id, app = app, state = state or "",
    title = title and title.title or "", dir = fg.cwd or "" }
end

local args = rex.args
if not args.to then
  local out = {}
  local sessions = rex.call("session.list")
  for _, s in ipairs(sessions and sessions.sessions or {}) do
    rex.session.attach{ session_id = s.session_id } -- or Rex refuses the calls below
    local blocks = rex.call("session.list_blocks", { session_id = s.session_id })
    for _, b in ipairs(blocks and blocks.blocks or {}) do
      if b.creator_name == T then
        local a = agent(s.session_id, b.block_id)
        if a then
          a.label = s.label or ""
          a.here = s.session_id == rex.session_id
          out[#out + 1] = a
        end
      end
    end
  end
  return { agents = out }
end

-- Look again right before sending. The agent may have quit, which leaves a
-- shell, or may be asking for permission, which Enter would grant.
rex.session.attach{ session_id = args.session }
local a = agent(args.session, args.to)
if not a then return { error = "that pane no longer runs an agent" } end
if a.state == "blocked" then
  return { error = a.app .. " is waiting for an answer. Answer it first, then send again" }
end
local _, err = rex.call("block.event", { session_id = args.session, block_id = args.to,
  event = { type = "paste", payload = { text = args.text } } })
if err then return { error = err } end
rex.sleep(0.4) -- let the agent take the paste in before Enter
_, err = rex.block.call(T, "write", { session_id = args.session, block_id = args.to, data = "\r" })
if err then return { error = err } end
return { agents = { a } }
