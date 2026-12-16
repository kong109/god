export default function register(api) {
  api.on('input',(event,ctx)=>{
    try { submit(event.text,ctx.sessionManager.getSessionId(),event.source,undefined,undefined,ctx.cwd) } catch {}
  })
}
