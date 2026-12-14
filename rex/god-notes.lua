-- Load from Rex init.lua with require("god-notes").
local terminal = "com.superlogical.terminal"

local function directory(id)
  local args = { block_id = id }
  local info = rex.block.call(terminal, "pwd", args)
  local path = info and info.pwd
  if path and path ~= "" then
    if path:match("^file://") then
      path = path:gsub("^file://[^/]*", ""):gsub("%%(%x%x)", function(hex)
        return string.char(tonumber(hex, 16))
      end)
    end
    return path
  end
  local proc = rex.block.call(terminal, "process", args) or {}
  return (proc.foreground or {}).cwd or (proc.child or {}).cwd
end

-- The client's visible tab can differ from the session's active window.
local function window_for(id)
  local view, err = rex.session.view{}
  if not view then error(err) end
  for _, window in ipairs(view.windows) do
    for _, layer in ipairs(window.layers) do
      for _, block in ipairs(layer.blocks) do
        if block.block_id == id then return window.window_id end
      end
    end
  end
  error("Select a terminal pane to open notes")
end

rex.action{
  name = "god_notes",
  title = "Open Directory Notes",
  category = "God",
  keywords = "god notes notebook",
  run = function(ctx)
    local id = ctx.block_id
    local window = window_for(id)
    local cwd = directory(id)
    if not cwd or cwd == "" then error("Can't determine the pane's working directory") end
    local layer, err = rex.session.new_layer{
      window_id = window,
      bounds = { 0.05, 0.05, 0.9, 0.9 },
      focus = true,
      layout = { block = {
        flavor = terminal .. ".shell",
        label = "god-notes",
        options = { cwd = cwd, command = { "sh", "-c", 'exec "$HOME/.local/bin/god-notes"' } },
      } },
    }
    if not layer then error(err) end
    return { block_id = layer.block_ids[1] }
  end,
}
