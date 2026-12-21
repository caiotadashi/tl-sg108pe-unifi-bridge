import { readFileSync } from 'node:fs'
import { once } from 'node:events'
import { target } from './sessao.mjs'
import { monitor } from './monitor.mjs'

async function run() {
  if (process.stdin.isTTY || process.argv.length !== 2) return 23
  const input = readFileSync(0)
  let auth
  try {
    if (input.length > 4096) return 23
    auth = JSON.parse(input.toString('utf8'))
  } finally {
    input.fill(0)
  }
  if (!auth || Object.keys(auth).length !== 2 ||
      ![auth.username, auth.password].every(s => typeof s === 'string' && s && !/[\r\n\0]/.test(s))) return 23
  return monitor(target(), auth, async data => {
    if (!process.stdout.write(JSON.stringify(data) + '\n')) await once(process.stdout, 'drain')
  }, {event: type => process.stdout.write('!' + type + '\n')})
}

// Exit on broken supervisor pipes without dumping exception details.
process.stdout.on('error', () => process.exit(23))
run().then(code => { process.exitCode = code }, () => { process.exitCode = 23 })
