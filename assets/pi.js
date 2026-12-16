import {execFile} from 'node:child_process'

export default function register(api) {
  api.on('input', (event,ctx) => {
    try { submit(event.text,ctx.sessionManager.getSessionId(),event.source,undefined,undefined,ctx.cwd) } catch {}
  })
  api.registerCommand?.('god', {
    description: 'Toggle /god logging for this agent and its delegates',
    handler: async (args,ctx) => {
      const match = /^ignore(?:\s+(on|off|status))?$/.exec(args.trim())
      const thread = ctx.sessionManager.getSessionId()
      if (!match || !thread) return ctx.ui.notify('Usage: /god ignore [on|off|status]', 'warning')
      const command = ['ignore', ...(match[1] ? [match[1]] : []), '--agent', harness, thread]
      await new Promise(resolve => {
        execFile(exe, command, {windowsHide:true}, (err,out,stderr) => {
          ctx.ui.notify([out,stderr].join(' ').trim() || err?.message || 'Check /god ignore status', err ? 'error' : 'info')
          resolve()
        })
      })
    },
  })
}
