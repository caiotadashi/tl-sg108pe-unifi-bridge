import { test } from 'node:test'
import assert from 'node:assert/strict'
import { IP, MODEL, FIRMWARE } from './leitura.mjs'
import { monitor } from './monitor.mjs'

const mac = '02:01:02:03:04:05'
const info = { ipAddress: IP, mac, hardware: MODEL, firmware: FIRMWARE, numPorts: 8 }
const rows = Array.from({length: 8}, (_, i) => ({port: i+1, enabled: true,
  actualSpeed: i === 7 ? 6 : 0, txGood: i, rxGood: 1300, txBad: 0, rxBad: 0}))
function timeout() { throw new Error('receive timed out after 6000ms') }

async function simulate(override = {}, count = 3) {
  const calls = {connect:0, info:0, login:0, config:0, stats:0, closed:0}
  const samples = []
  const waits = []
  let ms = 1000
  function invoke(name, normal) {
    const n = ++calls[name]
    if (n > 15) throw new Error('too many calls')
    return override[name] ? override[name](n) : normal
  }
  const code = await monitor(mac, {}, d => {
    samples.push(d)
    return samples.length < count
  }, {
    now: () => ms,
    wait: async delay => { waits.push(delay); ms += delay },
    connect: async () => {
      invoke('connect')
      const metadata = {countPresent:true, loginSent:false}
      return {metadata, close(){calls.closed++}, client:{
        getInfo: () => invoke('info', info), login: () => {
          if (override.token) override.token(calls.connect)
          metadata.loginSent = true
          return invoke('login')
        },
        getPorts: () => invoke('config', rows), getPortStatistics: () => invoke('stats', rows)
      }}
    }
  })
  return { code, calls, waits, samples }
}

test('reuses a single authenticated session and publishes only complete UDP snapshots', async () => {
  const r = await simulate()
  assert.equal(r.code, 0)
  assert.deepEqual(r.calls,{connect:1, info:1, login:1, config:3, stats:3, closed:1})
  assert.deepEqual(r.waits,[15000,15000])
  assert.equal(r.samples.length,3)
  assert.ok(r.samples.every(d => d.source === 'udp' && d.ports.length === 8))
})
test('never sends credentials after an identity mismatch', async () => {
  const r = await simulate({info: () => ({ ...info, firmware:'other' })})
  assert.equal(r.code, 21)
  assert.equal(r.calls.login, 0)
  assert.equal(r.samples.length, 0)
})
test('login refusal or timeout stops without any retry', async () => {
  for (const login of [timeout, () => { throw new Error('switch returned error code 1') }]) {
    const r = await simulate({login})
    assert.equal(r.code, login === timeout ? 25 : 20)
    assert.equal(r.calls.login, 1)
    assert.equal(r.calls.config, 0)
    assert.equal(r.calls.closed, 1)
  }
})
test('a lost session request can be retried before sending any credentials', async () => {
  const r = await simulate({token:n=>{ if(n===1) timeout() }})
  assert.equal(r.code, 0)
  assert.equal(r.calls.info, 2)
  assert.equal(r.calls.login, 1)
  const fail = await simulate({token:timeout})
  assert.equal(fail.code, 27)
  assert.equal(fail.calls.login, 0)
})
test('restarts both GETs after dropped statistics without a new login', async () => {
  const r = await simulate({stats:n=> n===2 ? timeout() : rows})
  assert.equal(r.calls.login, 1)
  assert.equal(r.calls.config, 4)
  assert.equal(r.samples.length, 3)
  assert.ok(r.waits.includes(1000))
})
test('two failed GETs recover on the original session', async () => {
  const r = await simulate({stats:n=>[1,2].includes(n) ? timeout() : rows})
  assert.equal(r.calls.login, 1)
  assert.equal(r.calls.config, 5)
  assert.deepEqual(r.waits,[1000,5000,15000,15000])
})
test('recovers after three failed reads, checks identity again before reauthentication', async () => {
  const r = await simulate({stats:n=>[2,3,4].includes(n) ? timeout() : rows})
  assert.equal(r.code, 0)
  assert.deepEqual(r.calls,{connect:2, info:2, login:2, config:6, stats:6, closed:2})
  assert.deepEqual(r.waits,[15000,1000,5000,39000,15000])
  assert.equal(r.samples.length,3)
})
test('no repeated authentication when a new session cannot read', async () => {
  const r = await simulate({stats:timeout})
  assert.equal(r.code, 22)
  assert.equal(r.calls.login, 1)
  assert.equal(r.samples.length, 0)
})
test('identity timeouts have backoff and a finite startup budget', async () => {
  const r = await simulate({info:timeout})
  assert.equal(r.code, 22)
  assert.equal(r.calls.login, 0)
  assert.deepEqual(r.waits,[5000,10000])
})
test('malformed data stops the loop without refreshing the last good sample', async () => {
  const r = await simulate({config:n=>n===2 ? rows.slice(1) : rows})
  assert.equal(r.code, 21)
  assert.equal(r.calls.login, 1)
  assert.equal(r.samples.length, 1)
})
