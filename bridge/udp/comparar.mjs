import { readFileSync } from 'node:fs';

const contadores = ['tx_good', 'tx_bad', 'rx_good', 'rx_bad'];
const links = new Set(['Link Down', '1000Full', '100Full', '100Half', '10Full', '10Half']);
const limiteUint64 = (1n << 64n) - 1n;

function exigir(condicao, mensagem) {
  if (!condicao) throw new Error(mensagem);
}

function lerSnapshot(caminho, nome) {
  let dados;
  try {
    dados = readFileSync(caminho, 'utf8');
  } catch {
    throw new Error(`${nome}: falha ao ler o arquivo`);
  }

  let snapshot;
  try {
    snapshot = JSON.parse(dados, (chave, valor, contexto) => {
      // Preserva todos os dígitos dos contadores uint64 do Go.
      if (contadores.includes(chave) && /^\d+$/.test(contexto?.source ?? '')) {
        return BigInt(contexto.source);
      }
      return valor;
    });
  } catch {
    throw new Error(`${nome}: JSON inválido`);
  }

  exigir(Number.isSafeInteger(snapshot?.observed), `${nome}: instante inválido`);
  exigir(typeof snapshot.model === 'string' && snapshot.model.trim()
    && typeof snapshot.firmware === 'string' && snapshot.firmware.trim(),
    `${nome}: modelo ou firmware inválido`);
  exigir(Array.isArray(snapshot.ports) && snapshot.ports.length === 8,
    `${nome}: são necessárias oito portas`);

  const portas = new Map();
  for (const porta of snapshot.ports) {
    const indice = porta?.index;
    exigir(Number.isInteger(indice) && indice >= 1 && indice <= 8 && !portas.has(indice),
      `${nome}: índice de porta inválido ou repetido`);
    exigir(typeof porta.enabled === 'boolean' && links.has(porta.link)
      && (porta.enabled || porta.link === 'Link Down'),
    `${nome}: estado ou link inválido na porta ${indice}`);
    for (const contador of contadores) {
      const valor = porta[contador];
      exigir(typeof valor === 'bigint' && valor <= limiteUint64,
        `${nome}: contador ${contador} inválido na porta ${indice}`);
    }
    portas.set(indice, porta);
  }
  return { ...snapshot, ports: portas };
}

function comparar(antes, udp, depois) {
  exigir((antes.source === undefined || antes.source === 'ardia') &&
    (depois.source === undefined || depois.source === 'ardia') &&
    (udp.source === undefined || udp.source === 'udp'), 'origem de leitura incorreta');
  exigir(antes.observed <= udp.observed && udp.observed <= depois.observed,
    'instantes fora da ordem esperada');
  exigir(depois.observed - antes.observed <= 120, 'janela superior a 120 segundos');
  exigir(antes.model === udp.model && udp.model === depois.model
    && antes.firmware === udp.firmware && udp.firmware === depois.firmware,
  'modelo ou firmware divergente');

  for (const [indice, inicial] of antes.ports) {
    const leitura = udp.ports.get(indice);
    const final = depois.ports.get(indice);
    exigir(inicial.enabled === leitura.enabled && leitura.enabled === final.enabled,
      `estado administrativo divergente na porta ${indice}`);
    exigir(inicial.link === leitura.link && leitura.link === final.link,
      `link divergente na porta ${indice}`);
    for (const contador of contadores) {
      exigir(inicial[contador] <= final[contador],
        `contador ${contador} diminuiu entre leituras HTTP na porta ${indice}`);
      exigir(inicial[contador] <= leitura[contador] && leitura[contador] <= final[contador],
        `contador ${contador} do UDP fora do intervalo HTTP na porta ${indice}`);
    }
  }

  return antes.ports.size * contadores.length;
}

try {
  exigir(process.argv.length === 5,
    'uso: node bridge/udp/comparar.mjs antes.json udp.json depois.json');
  exigir(JSON.parse('0', (_chave, _valor, contexto) => contexto?.source) === '0',
    'é necessário Node.js 22 ou mais recente para ler contadores uint64');
  const antes = lerSnapshot(process.argv[2], 'HTTP antes');
  const udp = lerSnapshot(process.argv[3], 'UDP');
  const depois = lerSnapshot(process.argv[4], 'HTTP depois');
  const comparados = comparar(antes, udp, depois);
  console.log(`Comparação consistente em ${antes.ports.size} portas e ${comparados} contadores.`);
} catch (erro) {
  console.error(`Comparação inconclusiva: ${erro.message}.`);
  process.exitCode = 1;
}
