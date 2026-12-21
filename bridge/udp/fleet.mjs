import { once } from 'node:events'
import { isIPv4 } from 'node:net'
import { networkInterfaces } from 'node:os'
import { createInterface } from 'node:readline'
import { pathToFileURL } from 'node:url'
import { FIRMWARE, ReadError } from './leitura.mjs'
import { identify, open, readPorts } from './sessao.mjs'

const macPattern = /^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$/i
const transient = new Set(['ENETDOWN', 'EHOSTDOWN', 'ENETUNREACH', 'EHOSTUNREACH',
  'EADDRNOTAVAIL', 'ETIMEDOUT', 'ECONNREFUSED'])
const ipv4 = address => address.split('.').reduce((value, octet) => (value << 8) | Number(octet), 0)
const validMac = mac => macPattern.test(mac) && mac !== '00:00:00:00:00:00' &&
  !(parseInt(mac.slice(0, 2), 16) & 1)
const validText = value => typeof value === 'string' && value.trim().length > 0 && !/[\u0000-\u001f\u007f]/u.test(value)

function privateIP(ip) {
  if (!isIPv4(ip)) return false
  const [a, b] = ip.split('.').map(Number)
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)
}

function getSource(interfaces, iface) {
  if (!Object.hasOwn(interfaces, iface)) return undefined
  // Match the address-selection order of the pinned transport.
  return interfaces[iface]?.find(address => address.family === 'IPv4' && !address.internal &&
    address.mac && address.mac !== '00:00:00:00:00:00')
}

function destinationError(ip, source, interfaces, routed) {
  const address = ipv4(ip)
  const mask = ipv4(source.netmask)
  const network = ipv4(source.address) & mask
  const broadcast = network | ~mask
  if (Object.values(interfaces).some(addresses => addresses?.some(local => local.address === ip))) return 'invalid'
  if ((address & mask) === network) return address === network || address === broadcast ? 'invalid' : null
  // Keep remote subnet boundaries and every non-approved destination out.
  if (routed !== true) return 'subnet'
  return (address & 255) === 0 || (address & 255) === 255 ? 'invalid' : null
}

function classify(error, phase) {
  if (transient.has(error?.code) || /^receive timed out\b/i.test(error?.message ?? '')) {
    return phase === 'auth' ? 'login_timeout' : 'timeout'
  }
  if (phase === 'interface') return 'interface'
  if (phase === 'identity') return 'identity'
  if (error instanceof ReadError) return 'invalid'
  if (/^switch returned error code \d+$/.test(error?.message ?? '')) return 'auth'
  return 'invalid'
}

export function createFleet({ interfaces = networkInterfaces, connect = open } = {}) {
  const sessions = new Map()

  return async request => {
    const id = validText(request?.id) ? request.id : null
    const failure = error => ({ id, error })
    if (id === null) return failure('invalid')
    if (request.forget === true) {
      if (Object.keys(request).length !== 2) return failure('invalid')
      sessions.delete(id)
      return { id, forgot: true }
    }

    const { ip, mac, iface, firmware = FIRMWARE, username, password } = request
    if (!privateIP(ip) || typeof mac !== 'string' || !validMac(mac) ||
        !validText(iface) || !validText(firmware) || !validText(username) || !validText(password)) {
      sessions.delete(id)
      return failure('invalid')
    }

    let session
    let phase = 'interface'
    try {
      const addresses = interfaces()
      const source = getSource(addresses, iface)
      if (!source || !isIPv4(source.address) || !isIPv4(source.netmask) || !validMac(source.mac)) {
        sessions.delete(id)
        return failure('interface')
      }
      const blocked = destinationError(ip, source, addresses, request.routed)
      if (blocked) {
        sessions.delete(id)
        return failure(blocked)
      }

      const normalizedMac = mac.toUpperCase()
      const key = JSON.stringify([ip, normalizedMac, iface, firmware, username, password,
        source.address, source.mac, source.netmask])
      let previous = sessions.get(id)
      if (previous?.key !== key) {
        sessions.delete(id)
        previous = undefined
      }
      session = await connect(normalizedMac, { username, password }, false,
        { iface, ip, source, client: previous?.client })
      phase = 'identity'
      await identify(session, normalizedMac, { ip, firmware })
      if (!previous) {
        phase = 'auth'
        await session.client.login()
        sessions.set(id, { key, client: session.client })
      }
      phase = 'tables'
      return { id, snapshot: await readPorts(session.client, undefined, firmware) }
    } catch (error) {
      const code = classify(error, phase)
      if (code !== 'timeout') sessions.delete(id)
      return failure(code)
    } finally {
      session?.close()
    }
  }
}

async function run() {
  if (process.stdin.isTTY || process.argv.length !== 2) return 23
  const read = createFleet()
  const lines = createInterface({ input: process.stdin, crlfDelay: Infinity, terminal: false })
  for await (const line of lines) {
    let request
    try {
      request = JSON.parse(line)
    } catch {}
    const result = await read(request)
    if (!process.stdout.write(JSON.stringify(result) + '\n')) await once(process.stdout, 'drain')
  }
  return 0
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.stdout.on('error', () => process.exit(23))
  run().then(code => { process.exitCode = code }, () => { process.exitCode = 23 })
}
