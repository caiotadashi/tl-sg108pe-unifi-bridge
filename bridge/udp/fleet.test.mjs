import assert from 'node:assert/strict'
import { test } from 'node:test'
import { PortSpeed } from 'tplink-escp'
import { createFleet } from './fleet.mjs'
import { FIRMWARE, MODEL } from './leitura.mjs'

const request = { id: 'one', ip: '10.0.0.2', mac: '02:00:00:00:00:02', iface: 'eth0',
  username: 'example', password: 'fixture' }
const source = { family: 'IPv4', address: '10.0.0.1', netmask: '255.255.255.0',
  mac: '02:00:00:00:00:01', internal: false }

function fixture() {
  const events = []
  const state = {}
  const ports = Array.from({ length: 8 }, (_, i) => ({ port: i + 1, enabled: true,
    actualSpeed: PortSpeed.LINK_DOWN, txGood: 1, txBad: 0, rxGood: 2, rxBad: 0 }))
  let active
  const read = createFleet({
    interfaces: () => ({ eth0: [source], eth1: [{ ...source, address: '10.0.0.5' }] }),
    connect: async (mac, _auth, extra, { iface, ip, client: previous }) => {
      assert.equal(active, undefined)
      assert.equal(extra, false)
      assert.equal(iface, request.iface)
      events.push(previous ? 'resume' : 'open')
      const client = previous ?? {
        async getInfo() {
          events.push('identity')
          return { ipAddress: active.ip, mac: active.mac, firmware: state.firmware ?? FIRMWARE,
            hardware: state.hardware ?? MODEL, numPorts: 8 }
        },
        async login() {
          events.push('login')
          if (state.loginTimeout) throw new Error('receive timed out after 6000ms')
          if (state.refuse) throw new Error('switch returned error code 1')
        },
        async getPorts() {
          events.push('ports')
          return ports
        },
        async getPortStatistics() {
          events.push('stats')
          if (state.timeout) throw new Error('receive timed out after 6000ms')
          return ports
        }
      }
      active = { ip, mac }
      return { client, metadata: { countPresent: true }, close() {
        events.push('close')
        active = undefined
      } }
    }
  })
  return { read, events, state }
}

test('identifies on each transport and reuses only a matching authenticated client', async () => {
  const { read, events } = fixture()
  assert.equal((await read(request)).snapshot.ports.length, 8)
  assert.equal((await read(request)).snapshot.firmware, FIRMWARE)
  assert.equal((await read({ ...request, password: 'new-fixture' })).snapshot.source, 'udp')
  assert.deepEqual(await read({ id: request.id, forget: true }), { id: request.id, forgot: true })
  assert.equal((await read({ ...request, password: 'new-fixture' })).snapshot.model, MODEL)
  assert.deepEqual(events, [
    'open', 'identity', 'login', 'ports', 'stats', 'close',
    'resume', 'identity', 'ports', 'stats', 'close',
    'open', 'identity', 'login', 'ports', 'stats', 'close',
    'open', 'identity', 'login', 'ports', 'stats', 'close'
  ])
})

test('rejects invalid destinations and credentials before opening sockets', async () => {
  const { read, events } = fixture()
  for (const fields of [
    { ip: '10.0.0.0' }, { ip: '10.0.0.1' }, { ip: '10.0.0.5' }, { ip: '10.0.0.255' },
    { ip: '8.8.8.8' }, { mac: 'FF:FF:FF:FF:FF:FF' }, { password: '' }
  ]) assert.deepEqual(await read({ ...request, ...fields }), { id: request.id, error: 'invalid' })
  assert.deepEqual(await read({ ...request, iface: 'missing' }), { id: request.id, error: 'interface' })
  assert.deepEqual(events, [])
})

test('routed unicast requires opt-in and identity before login', async () => {
  const { read, events, state } = fixture()
  const remote = { ...request, ip: '10.0.1.2' }
  for (const routed of [false, undefined, 'true']) {
    assert.equal((await read({ ...remote, routed })).error, 'subnet')
  }
  for (const ip of ['10.0.1.0', '10.0.1.255', '10.0.0.5', '10.0.0.255', '8.8.8.8']) {
    assert.equal((await read({ ...remote, ip, routed: true })).error, 'invalid')
  }
  assert.deepEqual(events, [])
  const approved = { ...remote, routed: true }
  state.hardware = 'wrong model'
  assert.equal((await read(approved)).error, 'identity')
  assert.deepEqual(events.splice(0), ['open', 'identity', 'close'])
  state.hardware = MODEL
  state.loginTimeout = true
  assert.equal((await read(approved)).error, 'login_timeout')
  assert.deepEqual(events.splice(0), ['open', 'identity', 'login', 'close'])
  state.loginTimeout = false
  assert.equal((await read(approved)).snapshot.ports.length, 8)
  assert.equal((await read(remote)).error, 'subnet')
})

test('closes on failure and only preserves authentication after a timeout', async () => {
  const { read, events, state } = fixture()
  state.firmware = 'synthetic build'
  assert.deepEqual(await read(request), { id: request.id, error: 'identity' })
  assert.deepEqual(events.splice(0), ['open', 'identity', 'close'])
  const configured = { ...request, firmware: state.firmware }
  state.refuse = true
  assert.deepEqual(await read(configured), { id: request.id, error: 'auth' })
  assert.deepEqual(events.splice(0), ['open', 'identity', 'login', 'close'])
  state.refuse = false
  state.timeout = true
  assert.deepEqual(await read(configured), { id: request.id, error: 'timeout' })
  assert.deepEqual(events.splice(0), ['open', 'identity', 'login', 'ports', 'stats', 'close'])
  state.timeout = false
  assert.equal((await read(configured)).snapshot.firmware, configured.firmware)
  assert.deepEqual(events.splice(0), ['resume', 'identity', 'ports', 'stats', 'close'])
  state.hardware = 'other model'
  assert.deepEqual(await read(configured), { id: request.id, error: 'identity' })
  assert.deepEqual(events.splice(0), ['resume', 'identity', 'close'])
  state.hardware = MODEL
  assert.ok((await read(configured)).snapshot)
  assert.deepEqual(events, ['open', 'identity', 'login', 'ports', 'stats', 'close'])
})
