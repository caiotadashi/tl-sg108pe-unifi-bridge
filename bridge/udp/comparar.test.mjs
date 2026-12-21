import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const cli = fileURLToPath(new URL('./comparar.mjs', import.meta.url));

function snapshot(observed) {
  return {
    observed,
    model: 'Modelo sintético',
    firmware: 'Firmware sintético',
    ports: Array.from({ length: 8 }, (_, i) => ({
      index: i + 1,
      enabled: true,
      link: 'Link Down',
      tx_good: 'CONTADOR',
      tx_bad: 0,
      rx_good: 3,
      rx_bad: 0,
    })),
  };
}

function executar(t, alterar = () => {}) {
  const pasta = mkdtempSync(join(tmpdir(), 'comparar-portas-'));
  t.after(() => rmSync(pasta, { recursive: true, force: true }));
  const leituras = [snapshot(100), snapshot(100), snapshot(220)];
  const contagens = ['18446744073709551613', '18446744073709551614', '18446744073709551615'];
  alterar(leituras, contagens);
  const caminhos = leituras.map((leitura, i) => {
    const caminho = join(pasta, `sintetico-${i}.json`);
    const dados = typeof leitura === 'string' ? leitura
      : JSON.stringify(leitura).replaceAll('"CONTADOR"', contagens[i]);
    writeFileSync(caminho, dados);
    return caminho;
  });
  return spawnSync(process.execPath, [cli, ...caminhos], { encoding: 'utf8' });
}

test('compara por índice, preserva uint64 e aceita a janela de 120 s', (t) => {
  const resultado = executar(t, ([, udp]) => udp.ports.reverse());
  assert.equal(resultado.status, 0, resultado.stderr);
  assert.match(resultado.stdout, /8 portas e 32 contadores/);
});

const casos = [
  ['UDP como referência web', ([,, depois]) => { depois.source = 'udp'; }, /origem/],
  ['web como UDP', ([, udp]) => { udp.source = 'ardia'; }, /origem/],
  ['ordem invertida', ([, udp]) => { udp.observed = 99; }, /fora da ordem/],
  ['janela longa', ([,, depois]) => { depois.observed = 221; }, /superior a 120/],
  ['modelo divergente', ([, udp]) => { udp.model = 'outro'; }, /modelo ou firmware/],
  ['índice repetido', ([, udp]) => { udp.ports[0].index = 2; }, /índice/],
  ['porta ausente', ([, udp]) => udp.ports.pop(), /oito portas/],
  ['estado divergente', ([, udp]) => { udp.ports[0].enabled = false; }, /estado administrativo/],
  ['link divergente', ([, udp]) => { udp.ports[0].link = '1000Full'; }, /link divergente/],
  ['contador fracionário', ([, udp]) => { udp.ports[0].rx_good = 3.5; }, /contador rx_good inválido/],
  ['contador negativo', ([, udp]) => { udp.ports[0].tx_bad = -1; }, /contador tx_bad inválido/],
  ['contador ausente', ([, udp]) => { delete udp.ports[0].rx_bad; }, /contador rx_bad inválido/],
  ['decréscimo HTTP', (_, valores) => { valores[2] = '18446744073709551612'; }, /diminuiu/],
  ['UDP abaixo da faixa', (_, valores) => { valores[1] = '18446744073709551612'; }, /fora do intervalo/],
  ['UDP acima da faixa', (_, valores) => { valores[2] = valores[0]; }, /fora do intervalo/],
  ['estouro uint64', (_, valores) => { valores[1] = '18446744073709551616'; }, /contador tx_good inválido/],
  ['JSON malformado', (leituras) => { leituras[1] = 'marcador-sintetico'; }, /JSON inválido/],
];

for (const [nome, alterar, diagnostico] of casos) {
  test(nome, (t) => {
    const resultado = executar(t, alterar);
    assert.equal(resultado.status, 1);
    assert.equal(resultado.stdout, '');
    assert.match(resultado.stderr, /Comparação inconclusiva/);
    assert.match(resultado.stderr, diagnostico);
    assert.doesNotMatch(resultado.stderr, /marcador-sintetico|Modelo sintético|sintetico-1\.json/);
  });
}
