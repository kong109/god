export default async function register(ctx) {
  return {'chat.message':async (event,output)=>{
    const text = (output.parts || []).filter(p=>p.type==='text' && !p.synthetic).map(p=>p.text).join('\n')
    submit(text,event.sessionID,'user',event.parentID,output.message?.id,ctx.directory)
  }}
}
