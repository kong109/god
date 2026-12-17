-- Load from Rex init.lua with require("god-notes").
local terminal = "com.superlogical.terminal"
local label = "god-notes"

local function command(cwd, ...)
  local cmd
  if cwd:match("^/?%a:[/\\]") or cwd:match("^\\\\") then
    cmd = {"cmd.exe", "/d", "/c", "%USERPROFILE%\\.local\\bin\\god-notes.exe"}
  else
    cmd = {"sh", "-c", 'exec "$HOME/.local/bin/god-notes" "$@"', "god-notes"}
  end
  for _,arg in ipairs({...}) do table.insert(cmd, arg) end
  return cmd
end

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
        if block.block_id == id then return window end
      end
    end
  end
  error("Select a terminal pane to open notes")
end

-- Older versions could leave several floats. Prefer the one in focus,
-- then the frontmost visible one, without closing anyone's drafts.
local function notes_layer(window, id)
  local candidate
  for _, layer in ipairs(window.layers) do
    if layer.kind == "floating" then
      for _, block in ipairs(layer.blocks) do
        if block.label == label then
          if block.block_id == id then return layer end
          if not candidate or layer.state ~= "minimized" then candidate = layer end
        end
      end
    end
  end
  return candidate
end

rex.action{
  name = "god_notes",
  title = "Toggle God Dashboard",
  category = "God",
  keywords = "god notes notebook",
  run = function(ctx)
    local id = ctx.block_id
    local window = window_for(id)
    local existing = notes_layer(window, id)
    if existing then
      local restore = existing.state == "minimized"
      if restore then
        local cwd = directory(id)
        for _, b in ipairs(existing.blocks) do
          if b.label == label then
            local cmd = command(cwd or directory(b.block_id) or "", "origin", b.block_id, id)
            local saved, err
            if type(rex.exec.session) == "function" then
              saved, err = rex.exec.session(cmd, {timeout=3})
            elseif not ctx.server or ctx.server == "" then
              saved, err = rex.exec(cmd, {timeout=3})
            end
            if not saved or not saved.ok then error(err or "Could not update the dashboard's invoking pane") end
          end
        end
      end
      local result, err = rex.session.set_layer_state{
        layer_id = existing.layer_id,
        state = restore and "normal" or "minimized",
        focus = restore,
      }
      if not result then error(err) end
      return result
    end

    local cwd = directory(id)
    if not cwd or cwd == "" then error("Can't determine the pane's working directory") end
    local layer, err = rex.session.new_layer{
      window_id = window.window_id,
      bounds = { 0.05, 0.05, 0.9, 0.9 },
      focus = true,
      layout = { block = {
        flavor = terminal .. ".shell",
        label = label,
        options = { cwd = cwd, command = command(cwd), env = { GOD_ORIGIN = id } },
      } },
    }
    if not layer then error(err) end
    return { block_id = layer.block_ids[1] }
  end,
}
