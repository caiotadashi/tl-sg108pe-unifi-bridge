import { test } from 'node:test'
import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import { OpCode, TlvType as T, assemblePacket, SwitchClient } from 'tplink-escp'
import { IP, MODEL, FIRMWARE, identity, snapshot, directed, requestGuard } from './leitura.mjs'

const example = '02:00:00:00:00:01'
const mac = Buffer.from(example.replaceAll(':', ''), 'hex')
const field = (type, value = '') => ({type, value: Buffer.from(value)})
const packet = (opCode, fields, dest = mac) => assemblePacket({
  version: 1, opCode, switchMac: dest, hostMac: mac, sequenceId: 1,
  errorCode: 0, checkLength: 0, fragmentOffset: 0, flag: 0, tokenId: 0, checksum: 0
}, fields)

test('all identity fields must match before login', () => {
  const info = { ipAddress: IP, hardware: MODEL, firmware: FIRMWARE, mac: example, numPorts: 8 }
  identity(info, example)
  identity({...info, numPorts: 0}, example, false)
  assert.throws(() => identity({...info, numPorts: 0}, example, true))
  assert.throws(() => identity({...info, numPorts: 7}, example, true))
  for (const k of Object.keys(info)) assert.throws(() => identity({...info, [k]: null}, example))
})

test('only empty allowlisted GET and one credential-only LOGIN', () => {
  const guard = requestGuard(mac, false)
  const login = [field(T.USERNAME, 'demo'), field(T.PASSWORD, 'demo')]
  for (const type of [T.HOSTNAME, T.GET_TOKEN_ID, T.PORTS, T.PORT_STATISTICS]) {
    assert.equal(guard(packet(OpCode.GET, [field(type)])), type)
  }
  for (const type of [T.SAVE, T.REBOOT, T.CABLE_TEST, T.SYSTEM_UPGRADE, T.POE_PORT]) {
    assert.throws(() => guard(packet(OpCode.GET, [field(type)])))
  }
  assert.throws(() => guard(packet(OpCode.GET, [field(T.PORTS, 'a')])))
  assert.throws(() => guard(packet(OpCode.GET, [field(T.PORTS)], Buffer.alloc(6))))
  assert.throws(() => guard(packet(OpCode.DISCOVERY, [])))
  assert.throws(() => guard(packet(OpCode.SET, [field(T.PORTS)])))
  assert.throws(() => guard(packet(OpCode.LOGIN, [...login, field(T.PORTS, 'a')])))
  guard(packet(OpCode.LOGIN, login))
  assert.throws(() => guard(packet(OpCode.LOGIN, login)))
})

function fake(responses = []) {
  const recv_ = new EventEmitter()
  const send_ = new EventEmitter()
  const delivered = []
  const sent = []
  recv_.on('message', x => delivered.push(x))
  recv_.setBroadcast = send_.setBroadcast = x => assert.equal(x, false)
  send_.send = (...args) => sent.push(args.slice(3, 5))
  const t = { recv_, send_, queue: [], host: { mac }, setSessionCipher() {},
    async send(buf) { send_.send(buf, 0, buf.length, 29808, '255.255.255.255', () => {}) },
    async receiveAssembled() { return responses.shift() ?? packet(OpCode.RETURN, []) }
  }
  const metadata = directed(t, mac, true)
  const client = new SwitchClient({switchMac: example, username: 'demo', password: 'demo'})
  client.transport = t
  return { t, client, sent, delivered, metadata }
}

test('actual client call sequence goes only to lab IP and never broadcasts', async () => {
  const {client, sent, t, delivered, metadata} = fake()
  await client.getInfo()
  assert.equal(metadata.countPresent, false)
  assert.equal(metadata.loginSent, false)
  await client.login()
  assert.equal(metadata.loginSent, true)
  await client.getPorts()
  await client.getPortStatistics()
  assert.deepEqual(sent, Array(5).fill([29808, IP]))
  await assert.rejects(client.login(), /bloqueada/)
  await assert.rejects(client.getLoopPrevention(), /ausente/)
  for (const s of [t.send_, t.recv_]) {
    s.emit('message', 'other', {address: '192.0.2.2', port: 29808})
    s.emit('message', 'other', {address: IP, port: 30000})
    s.emit('message', 'ok', {address: IP, port: 29808})
  }
  assert.deepEqual(delivered, ['ok', 'ok'])
  assert.equal(metadata.datagrams, 2)
  await client.getPorts()
  assert.equal(metadata.datagrams, 0)
})

test('SDK parses two simulated eight-port tables without calling the network', async () => {
  const rows = Array.from({length: 8}, (_, i) => i+1)
  const configs = rows.map(port => field(T.PORTS, [port, 1, 0, 1, port === 8 ? 6 : 0, 0, 0]))
  const counters = rows.map(port => {
    const v = Buffer.alloc(19)
    v[0] = port
    v.writeUInt32BE(port * 1000, 3)
    v.writeUInt32BE(port, 7)
    v.writeUInt32BE(0xffffffff - port, 11)
    v.writeUInt32BE(32 + port, 15)
    return field(T.PORT_STATISTICS, v)
  })
  const {client} = fake([packet(OpCode.RETURN, configs), packet(OpCode.RETURN, counters.reverse())])
  const sample = snapshot(await client.getPorts(), await client.getPortStatistics())
  assert.deepEqual(sample.ports[7], {index: 8, enabled: true, link: '1000Full', tx_good: 8000,
    tx_bad: 8, rx_good: 0xffffffff-8, rx_bad: 40})
})

test('rejects mismatched reply MAC and non-boolean port flags before SDK conversion', async () => {
  const {client} = fake([
    packet(OpCode.RETURN, [], Buffer.alloc(6)),
    packet(OpCode.RETURN, [field(T.PORTS, [1, 2, 0, 1, 0, 0, 0])]),
    packet(OpCode.RETURN, [field(T.IGMP_SNOOPING, [3])])
  ])
  await assert.rejects(client.getInfo(), /MAC/)
  await assert.rejects(client.getPorts(), /administrativo/)
  await assert.rejects(client.getIgmpSnooping(), /indicador/)
})

test('joins all eight ports by index and rejects bogus data', () => {
  const config = Array.from({length: 8}, (_, i) => ({port: i+1, enabled: true,
    actualSpeed: i === 7 ? 6 : 0}))
  const stats = config.map(({port}) => ({port, txGood: port, rxGood: 0xffffffff, txBad: 0, rxBad: 9})).reverse()
  const data = snapshot(config, stats, 100)
  assert.deepEqual(data.ports[7], { index: 8, enabled: true, link: '1000Full', tx_good: 8,
    tx_bad: 0, rx_good: 0xffffffff, rx_bad: 9 })
  assert.throws(() => snapshot(config.slice(1), stats))
  assert.throws(() => snapshot([...config.slice(1),config[1]], stats))
  for (const v of [NaN, -1, 0x100000000, null, 1.2]) {
    assert.throws(() => snapshot(config, [{...stats[0], txBad: v}, ...stats.slice(1)]))
  }
  config[7].enabled = false
  assert.throws(() => snapshot(config, stats))
})

test('reports the negotiated speed per port independently of the configured speed', () => {
  const config = Array.from({length: 8}, (_, i) => ({
    port: i + 1, enabled: true, speed: 1, actualSpeed: i < 2 ? 5 : 6
  }))
  const stats = config.map(({port}) => ({port, txGood: 0, rxGood: 0, txBad: 0, rxBad: 0}))
  const data = snapshot(config.reverse(), stats, 100)
  assert.deepEqual(data.ports.map(p => p.link), ['100Full', '100Full', ...Array(6).fill('1000Full')])
})
