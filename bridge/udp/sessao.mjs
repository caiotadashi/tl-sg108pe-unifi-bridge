import { readFileSync } from 'node:fs'
import { setTimeout as sleep } from 'node:timers/promises'
import { SwitchClient, UdpTransport } from 'tplink-escp'
import { check, directed, identity, snapshot } from './leitura.mjs'

export function target() {
  const mac = readFileSync(new URL('../../.analise/bridge/mac', import.meta.url), 'utf8').trim().toUpperCase()
  check(/^(?:[0-9A-F]{2}:){5}[0-9A-F]{2}$/.test(mac) && !(parseInt(mac.slice(0, 2), 16) & 1) &&
    mac !== '00:00:00:00:00:00', 'MAC local inválido')
  return mac
}

export async function open(mac, { username, password }, extra = false, {
  iface = 'en0', ip, source, client: previous
} = {}) {
  const transport = new UdpTransport(iface)
  try {
    await transport.start()
    check(source ? transport.host.ip === source.address &&
      transport.host.mac.toString('hex') === source.mac.replaceAll(':', '').toLowerCase() :
      /^192\.168\.1\.\d+$/.test(transport.host.ip), 'interface incorreta')
    const metadata = directed(transport, Buffer.from(mac.replaceAll(':', ''), 'hex'),
      extra, { ip, allowLogin: !previous })
    // Space out the utility's requests, including the two steps of login.
    const send = transport.send
    let last = -Infinity
    transport.send = async (...args) => {
      const delay = last + 250 - performance.now()
      if (delay > 0) await sleep(delay)
      await send(...args)
      last = performance.now()
    }
    const client = previous ??
      new SwitchClient({ switchMac: mac, interface: iface, timeout: 6000, username, password })
    client.transport = transport
    return { client, metadata, close: () => {
      transport.close()
      client.transport = undefined
    } }
  } catch (err) {
    transport.close()
    throw err
  }
}

export async function identify({ client, metadata }, mac, expected) {
  const info = await client.getInfo()
  identity(info, mac, metadata.countPresent, expected)
}

export async function readPorts(client, phase = () => {}, firmware) {
  phase('ports')
  const config = await client.getPorts()
  phase('stats')
  const stats = await client.getPortStatistics()
  return { ...snapshot(config, stats, undefined, firmware), source: 'udp' }
}
