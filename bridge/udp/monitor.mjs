import { setTimeout as sleep } from 'node:timers/promises'
import { identify, open, readPorts } from './sessao.mjs'

const network = new Set(['ENETDOWN', 'EHOSTDOWN', 'ENETUNREACH', 'EHOSTUNREACH',
  'EADDRNOTAVAIL', 'ETIMEDOUT', 'ECONNREFUSED'])
function transient(err) {
  return network.has(err?.code) || /^receive timed out\b/i.test(err?.message ?? '')
}

// Return only a fixed exit status. Never forward a library exception to a log.
// A session stays open between reads. Only port GETs are retried within it.
export async function monitor(mac, auth, publish, {
  connect = open, wait = sleep, now = Date.now, event = () => {}
} = {}) {
  let lastLogin = -Infinity
  let everRead = false
  let offlineDelay = 5000
  while (true) {
    let session
    let phase = 'identity'
    let sessionRead = false
    try {
      session = await connect(mac, auth)
      await identify(session, mac)
      event('identity')
      phase = 'login'
      await session.client.login()
      lastLogin = now()
      event('authenticated')
      phase = 'ports'
      while (true) {
        let data
        let table
        // A fresh session may not yet answer table requests. Keep the same
        // login and discard BOTH tables if either GET times out.
        for (const delay of [0, 1000, 5000]) {
          if (delay) await wait(delay)
          try {
            data = await readPorts(session.client, name => { table = name })
            break
          } catch (err) {
            if (!transient(err)) throw err
            event(table === 'ports' ? 'ports_timeout' : 'stats_timeout')
            if (delay === 5000) throw err
          }
        }
        sessionRead = everRead = true
        offlineDelay = 5000
        if (await publish(data) === false) return 0
        await wait(15000)
      }
    } catch (err) {
      // Never resubmit a refused or ambiguous authentication. An unsupported
      // payload, changed identity or explicit switch error is also terminal.
      if (phase === 'login') {
        if (!transient(err)) return session.metadata.loginSent ? 20 : 24
        if (session.metadata.loginSent) return session.metadata.datagrams ? 26 : 25
        // Only an unanswered GET for the session token. No credential was
        // sent. Back off, then recheck the target on a fresh transport.
        if (!everRead && offlineDelay > 10000) return 27
      }
      if (!transient(err)) return 21
      if (phase === 'ports' && !sessionRead) return 22
      if (!everRead && offlineDelay > 10000) return 22
    } finally {
      session?.close()
    }
    // Device unavailable. Back off before identity-only probes. New login
    // requires fresh identity verification and a prior successful read.
    event('offline')
    await wait(Math.max(offlineDelay, 60000 - (now() - lastLogin)))
    offlineDelay = Math.min(60000, offlineDelay * 2)
  }
}
