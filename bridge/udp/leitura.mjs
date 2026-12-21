import { OpCode, TlvType as T, PortSpeed, packTlvs, splitPacket, unpackTlvs } from 'tplink-escp'

export const IP = '192.168.1.3'
export const MODEL = 'TL-SG108PE 5.0'
export const FIRMWARE = '1.0.0 Build 20220531 Rel.35386'
const LINKS = new Map([
  [PortSpeed.LINK_DOWN, 'Link Down'], [PortSpeed.M10_HALF, '10Half'],
  [PortSpeed.M10_FULL, '10Full'], [PortSpeed.M100_HALF, '100Half'],
  [PortSpeed.M100_FULL, '100Full'], [PortSpeed.M1000_FULL, '1000Full']
])

export class ReadError extends Error {}
export function check(valid, reason) {
  if (!valid) throw new ReadError(reason)
}

export function identity(info, mac, countPresent = true, { ip = IP, firmware = FIRMWARE } = {}) {
  check(info.ipAddress === ip && info.mac === mac, 'IP ou MAC divergente')
  check(info.hardware === MODEL, 'modelo ou revisão divergente')
  check(info.firmware === firmware, 'build divergente')
  // buildSwitchInfo defaults missing NUM_PORTS to zero. Only the tables
  // provide the actual count on builds that omit this field.
  check(countPresent ? info.numPorts === 8 : info.numPorts === 0, 'quantidade de portas divergente')
}

export function snapshot(config, stats, observed = Math.floor(Date.now() / 1000), firmware = FIRMWARE) {
  const configs = new Map(config.map(p => [p.port, p]))
  const counters = new Map(stats.map(p => [p.port, p]))
  check(config.length === 8 && stats.length === 8, 'quantidade inválida de registros')
  const ports = Array.from({ length: 8 }, (_, i) => {
    const index = i + 1
    const p = configs.get(index)
    const s = counters.get(index)
    check(p && s && typeof p.enabled === 'boolean', 'porta ausente, duplicada ou inválida')
    const link = LINKS.get(p.actualSpeed)
    check(link && (p.enabled || link === 'Link Down'), 'estado de link inválido')
    const values = { tx_good: s.txGood, tx_bad: s.txBad, rx_good: s.rxGood, rx_bad: s.rxBad }
    check(Object.values(values).every(v => Number.isInteger(v) && v >= 0 && v <= 0xffffffff),
      'contador inválido')
    return { index, enabled: p.enabled, link, ...values }
  })
  return { observed, model: MODEL, firmware, ports }
}

// Only a single empty GET field is allowed. LOGIN can also carry writes in
// this protocol, so permit only the two credential fields, at most once.
const basic = [T.HOSTNAME, T.GET_TOKEN_ID, T.PORTS, T.PORT_STATISTICS]
export const optional = [
  [T.IGMP_SNOOPING, 'getIgmpSnooping'], [T.LOOP_PREVENTION, 'getLoopPrevention'],
  [T.VLAN_ENABLED, 'getVlanEnabled'], [T.POE_RECOVERY_GLOBAL, 'getPoeRecoveryEnabled'],
  [T.POE_SYSTEM, 'getPoeSystem'], [T.POE_PORT, 'getPoePorts']
]

export function requestGuard(expectedMac, extra, allowLogin = true) {
  const allowed = new Set(extra ? [...basic, ...optional.map(([type]) => type)] : basic)
  let loginSent = false
  return packet => {
    const { header, payload } = splitPacket(packet)
    const fields = unpackTlvs(payload)
    check(header.switchMac.equals(expectedMac) && packTlvs(fields).equals(payload), 'destino ou campos inválidos')
    if (header.opCode === OpCode.GET) {
      check(fields.length === 1 && allowed.has(fields[0].type) && fields[0].value.length === 0,
        'consulta bloqueada')
      return fields[0].type
    }
    check(allowLogin && header.opCode === OpCode.LOGIN && !loginSent && fields.length === 2 &&
      fields[0].type === T.USERNAME && fields[1].type === T.PASSWORD &&
      fields.every(f => f.value.length > 1), 'operação bloqueada')
    loginSent = true
    return null
  }
}

// tplink-escp 0.3.0 sends to limited broadcast. Adapt only this instance,
// before passing it to SwitchClient. Never fall back to the default route.
export function directed(t, mac, extra, { ip = IP, allowLogin = true } = {}) {
  const sender = t.send_
  const receiver = t.recv_
  const metadata = { countPresent: true, loginSent: false, datagrams: 0 }
  const listeners = receiver.listeners('message')
  check(listeners.length === 1 && !sender.listenerCount('message'), 'transporte incompatível')
  const [handle] = listeners
  receiver.off('message', handle)
  const accept = (bytes, peer) => {
    if (peer.address !== ip || peer.port !== 29808) return
    metadata.datagrams++
    handle(bytes)
  }
  for (const socket of [sender, receiver]) {
    socket.setBroadcast(false)
    socket.on('message', accept)
  }
  t.queue.length = 0
  const sendTo = sender.send.bind(sender)
  sender.send = (buf, start, len, port, addr, done) => {
    check(port === 29808 && addr === '255.255.255.255' && typeof done === 'function',
      'chamada de transporte inesperada')
    return sendTo(buf, start, len, port, ip, done)
  }
  const guard = requestGuard(mac, extra, allowLogin)
  const send = t.send.bind(t)
  const receive = t.receiveAssembled.bind(t)
  let query
  t.send = (packet, ...args) => {
    query = guard(packet)
    metadata.datagrams = 0
    if (query === null) metadata.loginSent = true
    return send(packet, ...args)
  }
  t.receiveAssembled = async (...args) => {
    const response = await receive(...args)
    const { header, payload } = splitPacket(response)
    check(header.switchMac.equals(mac), 'MAC da resposta divergente')
    if (query === T.HOSTNAME) {
      metadata.countPresent = unpackTlvs(payload).some(f => f.type === T.NUM_PORTS)
    }
    if (!header.errorCode && query === T.PORTS) {
      const entries = unpackTlvs(payload).filter(f => f.type === T.PORTS)
      check(entries.every(f => f.value.length === 7 && f.value[1] <= 1), 'estado administrativo inválido')
    }
    if (!header.errorCode && optional.some(([type]) => type === query)) {
      // The library otherwise maps absent boolean fields to false.
      const fields = unpackTlvs(payload).filter(f => f.type === query)
      check(fields.length > 0, 'campo opcional ausente')
      if (query !== T.POE_PORT && query !== T.POE_SYSTEM) {
        check(fields.length === 1 && fields[0].value.length === 1 &&
          fields[0].value[0] <= 1, 'indicador desconhecido')
      }
    }
    return response
  }
  return metadata
}
