import assert from 'node:assert/strict'
import { test } from 'node:test'
import { credentials } from './credencial.mjs'

test('empty or cancelled entry never falls back to default credentials', () => {
  assert.throws(() => credentials('--padrao-confirmado', () => assert.fail()), /origem/)
  assert.throws(() => credentials('--janela', () => Buffer.from('\n')), /cancelada/)
  assert.throws(() => credentials('--janela', () => { throw new Error('sensitive') }),
    err => !String(err).includes('sensitive') && String(err).includes('cancelada'))
})

test('terminal only passes prompts and keeps stdout on private pipes', () => {
  let n = 0
  const auth = credentials('--terminal', (cmd, args, opts) => {
    assert.equal(cmd, '/usr/bin/python3')
    assert.deepEqual(opts.stdio, ['inherit', 'pipe', 'inherit'])
    assert.ok(!args.join(' ').includes('sintetico'))
    return Buffer.from('sintetico-' + (++n))
  })
  assert.deepEqual(auth, { username: 'sintetico-1', password: 'sintetico-2' })
})

for (const mode of ['--janela', '--chaves']) {
  test('only captures the selected local credential using private pipes ' + mode, () => {
    const calls = []
    const data = [Buffer.from('usuario-teste\n'), Buffer.from(' ficticia  \n')]
    const auth = credentials(mode, (bin, args, opts) => {
      assert.deepEqual(opts.stdio, ['ignore','pipe','pipe'])
      assert.ok(!args.join(' ').includes('ficticia'))
      calls.push([bin,args])
      return data[calls.length-1]
    })
    assert.deepEqual(auth, { username:'usuario-teste', password:' ficticia  ' })
    assert.equal(calls.length, 2)
    assert.ok(data.every(buf => buf.every(v => v === 0)))
    if (mode === '--janela') {
      assert.match(calls[1][1][1], /hidden answer/)
    } else {
      assert.equal(calls[1][0], '/usr/bin/security')
      assert.ok(calls[1][1].includes('tl-sg108pe-bridge.192.168.1.3'))
    }
  })
}
