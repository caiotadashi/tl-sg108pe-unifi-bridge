import { execFileSync } from 'node:child_process'
import { ReadError, check } from './leitura.mjs'

// No passwords on the command line. Do not propagate OS exceptions.
const account = [
  'set r to display dialog "Usuário atual do switch em 192.168.1.3" default answer "" with title "TL-SG108PE • Leitura UDP" buttons {"Cancelar", "Continuar"} default button "Continuar" cancel button "Cancelar" giving up after 180',
  'if gave up of r then error number -128',
  'return text returned of r'
].join('\n')

const secret = [
  'set r to display dialog "Senha atual do TL-SG108PE (192.168.1.3). Uma sessão para ler as portas e os indicadores solicitados. A senha não será salva." default answer "" with hidden answer with title "TL-SG108PE • Leitura UDP" buttons {"Cancelar", "Ler uma vez"} default button "Ler uma vez" cancel button "Cancelar" giving up after 180',
  'if gave up of r then error number -128',
  'return text returned of r'
].join('\n')

const terminal = [
  'import getpass, sys, warnings',
  'warnings.simplefilter("error", getpass.GetPassWarning)',
  'if not sys.stdin.isatty(): sys.exit(1)',
  'try:',
  '    value = getpass.getpass(sys.argv[1])',
  '    if not value: sys.exit(1)',
  '    sys.stdout.buffer.write(value.encode("utf-8"))',
  'except (Exception, KeyboardInterrupt): sys.exit(1)'
].join('\n')

function local(command, args, run, tty = false) {
  let output
  try {
    const stdio = tty ? ['inherit', 'pipe', 'inherit'] : ['ignore', 'pipe', 'pipe']
    output = run(command, args, { stdio, timeout: 190000, maxBuffer: 4096 })
    const value = output.toString('utf8').replace(/\r?\n$/, '')
    check(value.length && !/[\r\n\0]/.test(value), 'entrada inválida')
    return value
  } catch {
    throw new ReadError('entrada cancelada, vazia ou indisponível')
  } finally {
    if (Buffer.isBuffer(output)) output.fill(0)
  }
}

export function credentials(mode, run = execFileSync) {
  if (mode === '--terminal') {
    const ask = label => local('/usr/bin/python3', ['-I', '-c', terminal, label], run, true)
    return { username: ask('Usuário do switch (oculto): '), password: ask('Senha do switch (oculta): ') }
  }
  check(mode === '--janela' || mode === '--chaves', 'selecione a origem da credencial')
  const username = local('/usr/bin/osascript', ['-e', account], run)
  const password = mode === '--janela'
    ? local('/usr/bin/osascript', ['-e', secret], run)
    : local('/usr/bin/security', ['find-generic-password', '-s', 'tl-sg108pe-bridge.192.168.1.3',
      '-a', username, '-w'], run)
  return { username, password }
}
