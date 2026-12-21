import { readFileSync, mkdtempSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { execFileSync } from 'node:child_process'
import { setTimeout as sleep } from 'node:timers/promises'
import { TlvType as T } from 'tplink-escp'
import { check, optional, ReadError } from './leitura.mjs'
import { identify, open, readPorts, target } from './sessao.mjs'
import { credentials } from './credencial.mjs'

const args = process.argv.slice(2)
let phase = 'preparação'

function describe(error) {
  if (error instanceof ReadError) return error.message
  if (/timed out/i.test(error.message)) return 'tempo de resposta esgotado'
  const refusal = /^switch returned error code (\d+)$/.exec(error.message)
  if (refusal) return 'pedido recusado pelo switch, código ' + refusal[1]
  if (error.code === 'EADDRINUSE') return 'porta UDP ocupada'
  return 'falha de conexão ou resposta inválida'
}

async function capabilities(client) {
  for (const [type, method] of optional) {
    await sleep(180)
    console.error('Consultando', method)
    try {
      const result = await client[method]()
      if (type === T.POE_PORT) {
        check(result.length === 4 && [1,2,3,4].every(id => result.some(p => p.port === id)),
          'tabela PoE incompleta')
        console.error(method, result.map(p => ({ port: p.port, enabled: p.enabled,
          powerDeciwatt: p.powerDeciwatt, powerStatus: p.powerStatus })))
      } else if (type === T.POE_SYSTEM) {
        const { powerLimit, powerConsumption, powerRemain } = result
        console.error(method, { powerLimit, powerConsumption, powerRemain })
      } else {
        check(typeof result === 'boolean', 'indicador desconhecido')
        console.error(method, result)
      }
    } catch (err) {
      if (!(err instanceof ReadError && ['campo opcional ausente', 'indicador desconhecido',
        'tabela PoE incompleta'].includes(err.message))) throw err
      console.error(method, describe(err))
    }
  }
}

async function main() {
  const [mode, ...flags] = args
  const extra = flags.includes('--capacidades')
  const compare = flags.includes('--comparar')
  check((args.length === 1 && mode === '--identificar') ||
    (['--janela', '--terminal', '--chaves'].includes(mode) && flags.length === Number(extra) + Number(compare)),
    'use --identificar ou (--janela | --terminal | --chaves) [--capacidades] [--comparar]')
  const mac = target()
  const active = execFileSync('python3', ['-c',
    'from bridge.coletar import active_source; print(active_source() or "none")'], {
    cwd: new URL('../../', import.meta.url), encoding: 'utf8'
  }).trim()
  check(active !== 'udp', 'serviço UDP já ativo, use o comando verify')
  if (compare) check(active === 'ardia', 'inicie o coletor web para comparar')
  phase = 'credencial local'
  const auth = mode === '--identificar' ? {username: '', password: ''} : credentials(mode)
  const http = new URL('../../.analise/bridge/in/ports.json', import.meta.url)
  let capture
  let sample
  if (compare) {
    phase = 'referência HTTP'
    const before = readFileSync(http)
    const reference = JSON.parse(before)
    check(!reference.source || reference.source === 'ardia', 'referência não veio da web')
    const age = Date.now()/1000 - reference.observed
    check(age >= 0 && age <= 50, 'aguarde uma amostra HTTP com até 50 segundos')
    capture = mkdtempSync(new URL('../../.analise/udp-', import.meta.url))
    writeFileSync(join(capture, 'antes.json'), before, { mode: 0o600 })
  }
  phase = 'transporte UDP'
  const session = await open(mac, auth, extra)
  try {
    const { client, metadata } = session
    phase = 'identificação sem login'
    await identify(session, mac)
    console.error('IP, MAC, modelo e firmware conferidos.',
      metadata.countPresent ? 'Oito portas anunciadas.' : 'Contagem ausente na identificação.')
    if (mode === '--identificar') return

    phase = 'autenticação'
    try {
      await client.login()
    } catch (error) {
      phase = metadata.loginSent ? 'login' : 'solicitação de sessão'
      if (/timed out/i.test(error.message)) {
        console.error('Datagramas do IP e porta esperados durante esta etapa:', metadata.datagrams)
      }
      throw error
    }
    phase = 'leitura das portas e estatísticas'
    sample = await readPorts(client)
    if (compare) writeFileSync(join(capture, 'udp.json'), JSON.stringify(sample), { mode: 0o600 })
    if (extra) {
      phase = 'capacidades opcionais'
      try { await capabilities(client) }
      catch (err) {
        console.error('Consultas opcionais interrompidas (' + describe(err) + ').')
        process.exitCode = 1
      }
    }
  } finally {
    session.close()
  }
  if (compare) {
    phase = 'comparação HTTP'
    for (let i = 0; i < 70; i++) {
      const after = readFileSync(http)
      if (JSON.parse(after).observed > sample.observed) {
        writeFileSync(join(capture, 'depois.json'), after, { mode: 0o600 })
        const cli = fileURLToPath(new URL('./comparar.mjs', import.meta.url))
        try {
          const result = execFileSync(process.execPath, [cli,
            ...['antes','udp','depois'].map(name => join(capture, name+'.json'))])
          console.error(result.toString().trim())
          console.log(JSON.stringify(sample))
          return
        } catch { throw new ReadError('comparação inconclusiva, confira o diagnóstico do comparador') }
      }
      await sleep(1000)
    }
    throw new ReadError('faltou uma leitura HTTP posterior')
  }
  console.log(JSON.stringify(sample))
}

main().catch(err => {
  console.error('Interrompido na etapa de ' + phase + ' (' + describe(err) + ').')
  process.exitCode = 1
})
