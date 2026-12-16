-- Local Rex configuration action. Calls only the installed dashboard executable.
local windows = package.config:sub(1,1) == "\\"
local home = os.getenv(windows and "USERPROFILE" or "HOME")
local program = home .. (windows and "\\.local\\bin\\god-notes.exe" or "/.local/bin/god-notes")
rex.action{
  name = "god_history",
  title = "God History API",
  args = { request = "string" },
  run = function(ctx, args)
    local result, err = rex.exec({program, "rpc"}, {stdin=args.request, timeout=12})
    if not result then error(err) end
    if not result.ok then error("History service unavailable") end
    return {body=result.stdout}
  end
}
