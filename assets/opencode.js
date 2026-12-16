export default {
  id:'god-notes',
  async setup(ctx) {
    await ctx.session.hook('prompt',event=>{
      submit(event.prompt?.text,event.sessionID,event.metadata?.source || 'user',event.parentID,event.messageID,ctx.location?.directory)
    })
  }
}
