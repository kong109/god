// Installed by god-notes.
import {spawn} from 'node:child_process'
const exe = __GOD_BINARY__
const harness = __GOD_HARNESS__
function submit(prompt, session_id, source, parent_session_id, message_id, cwd) {
  if (!process.env.REX_BLOCK || typeof prompt !== 'string' || !prompt.trim()) return
  try {
    const proc = spawn(exe, ['hook',harness], {stdio:['pipe','ignore','ignore'],windowsHide:true})
    proc.on('error',()=>{})
    proc.stdin.on('error',()=>{})
    proc.stdin.end(JSON.stringify({prompt,session_id,source,parent_session_id,message_id,cwd}))
    proc.unref()
  } catch {}
}
