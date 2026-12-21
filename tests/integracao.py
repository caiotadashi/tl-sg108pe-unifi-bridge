"""Testes em uCsim. A ROM composta só existe na memória do simulador."""
from pathlib import Path
import json
import os
import re
import subprocess
import sys

from firmware import deslocamento, ler, resolver

OUT = Path(".analise/build")


def carregar(tipo, inicio, valores):
    for i in range(0, len(valores), 24):
        itens = " ".join(f"0x{v:02x}" for v in valores[i:i+24])
        yield f"set memory {tipo} 0x{inicio+i:x} {itens}"


def preparar(imagem):
    mapa = (OUT / "lab.map").read_text()

    def simbolo(nome):
        return int(re.search(r"C:\s+([0-9A-Fa-f]+)\s+_" + nome + r"\s", mapa)[1], 16)

    assert resolver(imagem, 0x1a3f) == (9, 0x8fc6)
    assert resolver(imagem, 0x1a45) == (9, 0x9068)
    comandos = []
    # Auxiliares aritméticos, acessores de XDATA e as funções da página 9.
    for start, end in ((0x24db, 0x24e4), (0x25bb, 0x25c8), (0x27f6, 0x2807),
                       (0x282d, 0x2837), (0x287d, 0x2889), (0x2938, 0x2944),
                       (0x2950, 0x2959), (0x2987, 0x2990), (0x4add, 0x4ae3),
                       (0x4b2b, 0x4b65), (0x4c29, 0x4c6a), (0x8eee, 0x90dc)):
        off = deslocamento(9, start)
        comandos.extend(carregar("rom", start, imagem[off:off + end-start]))
    for addr, alvo in ((0x1985, "mock_write"), (0x198b, "mock_read")):
        comandos.extend(carregar("rom", addr, b"\x02"+simbolo(alvo).to_bytes(2, "big")))
    return comandos, simbolo("done")


def executar(ambiente, frame, permitido=0x7f, anterior=0, inicial=0):
    comandos, fim = ambiente
    dados = bytes([permitido, anterior, inicial]) + len(frame).to_bytes(2, "little") + frame
    assert len(dados) <= 4096
    script = comandos + list(carregar("xram", 0xe000, dados))
    script += [f"run 0xa000 0x{fim:x}", "dx 0xd000 0xd00d", "quit", ""]
    processo = subprocess.run(["s51", "-q", "-c", "-", str(OUT / "lab.ihx")],
                              input="\n".join(script), capture_output=True, timeout=5,
                              encoding="latin-1", check=True)
    saida = processo.stdout.lower()
    valores = []
    for linha in saida.splitlines():
        if re.match(r"^0xd00[08]\s", linha):
            valores += [int(v, 16) for v in linha.split()[1:] if re.fullmatch("[0-9a-f]{2}", v)]
    if len(valores) != 14 or valores[-1] != 0xa5:
        raise RuntimeError("simulador não concluiu\n" + saida[-1000:])
    return valores[:13]


def testar(imagem):
    ambiente = preparar(imagem)
    casos = 0

    def verificar(frame, desligar=0, ligar=0, aceito=True, **kwargs):
        nonlocal casos
        original = kwargs.get("inicial", 0)
        final = (original | desligar) & ~ligar
        esperado = [int(aceito), desligar, ligar, (original ^ final).bit_count(), 0]
        esperado.extend(int(not (final & (1 << i))) for i in range(8))
        resultado = executar(ambiente, frame, **kwargs)
        if resultado != esperado:
            raise AssertionError((frame[:80], resultado, esperado))
        casos += 1

    for porta in range(1, 8):
        bit = 1 << (porta - 1)
        chave = f"switch.port.{porta}.status=".encode()
        verificar(chave + b"disabled\n", desligar=bit, permitido=bit)
        verificar(chave + b"enabled\r\n", ligar=bit, permitido=bit, inicial=bit)
        verificar(chave + b"disabled\n", permitido=bit, inicial=bit, desligar=bit)
        verificar(b"switch.port.1.name=Teste\n", anterior=bit, inicial=bit, permitido=bit, ligar=bit)
    # A lista de portas nunca pode liberar a porta de gerenciamento da bancada.
    for permitido in (0x80, 0x81, 0xfe, 0xff):
        verificar(b"switch.port.8.status=disabled\n", permitido=permitido, aceito=False)
        verificar(b"switch.port.8.status=enabled\n", permitido=permitido, inicial=0x80, aceito=False)
        verificar(b"switch.port.1.name=Teste\n", anterior=0x80, inicial=0x80,
                  permitido=permitido, aceito=False)
    verificar(b"switch.port.1.status=disabled\n", permitido=0x81, aceito=False)
    verificar(b"switch.port.1.status=disabled\nswitch.port.8.status=disabled\n",
              permitido=0x81, aceito=False)
    verificar(b"switch.port.1.status=disabled\nswitch.port.2.status=enabled\n",
              desligar=1, ligar=2, inicial=0x82)
    verificar(b"foo=" + b"a"*400 + b"\nswitch.port.3.status=disabled\n", desligar=4)
    verificar(b"switch.port.1.name=P1\n", inicial=4)
    verificar(Path("tests/porta3.cfg").read_bytes(), desligar=4, permitido=4)
    for erro in [b"8.status=disabled\n", b"0.status=enabled\n", b"9.status=disabled\n",
                 b"01.status=disabled\n", b"3.status=disabled", b"3.status=disabled\r",
                 b"1.status=enabled\n", b"3.status=off\n", b"3.status=disabled\0\n",
                 b"3.status=disabledgarbage\n", b"3.status=\n"]:
        verificar(b"switch.port.1.status=disabled\nswitch.port."+erro, aceito=False)
    verificar(b"switch.port.1.status=disabled\n", permitido=255, aceito=False)
    verificar(b"switch.port.1.status=disabled\n", permitido=0, aceito=False)
    verificar(b"foo=test\n", anterior=0x80, aceito=False)
    print(f"uCsim: {casos} casos aprovados com a leitura e a escrita administrativas do firmware.")


if __name__ == "__main__":
    if sys.argv[1:] == ["--fixture"]:
        # Entradas exclusivamente sintéticas do teste de sessão local.
        dados = sys.stdin.buffer.read(4092)
        if dados != Path("tests/porta3.cfg").read_bytes():
            raise ValueError("esperava a configuração sintética do laboratório")
        print(json.dumps(executar(preparar(ler(os.environ["LAB_IMAGE"])), dados, permitido=4)))
    else:
        testar(ler(*sys.argv[1:]))
