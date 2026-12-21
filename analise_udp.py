"""Verificação estática das imagens V5 e do utilitário TP-Link. Executar em Linux isolado."""
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import re
import subprocess
import tempfile
from zipfile import ZipFile

from firmware import deslocamento, referencia, resolver

# Reconhecimento só para esta análise. Não libera builds para a bancada de PHY.
IMAGENS = {
    "v5-20220930": "3eb6c84b31765abfd978d6ec11bd1ea7051c225cd82b50caedf561bae493cdad",
    "v5-20230218": "b21c1081d8d9aae55eef03da7ebe5d166285d5eeb9d1452d8c72ff08e478cc7c",
    "v5-marco": "8be5c999e4bbc213bf4c93d2986b6ca531ea50875f55a5b338c9420f26bc4634",
    "oficial-v5": "484f9bdcc159c61f594be7d01a25164e516200b14b2414e7da32f434ca9102e2",
}
INSTALADOR = "ed72361a9ede3bb5aec31b15bdaaebd90e097879475f59cc16c343e31244a771"
APLICATIVO = "558383dc5999d6c9862901d0d8d075c1c2bfe3a9b8577bcfce826b67e0908aaf"


def exigir(ok, msg):
    if not ok:
        raise ValueError(msg)


def abrir(nome, sufixo, tamanho, digest):
    with ZipFile(nome + ".zip") as pacote:
        item, = (i for i in pacote.infolist() if i.filename.endswith(sufixo))
        exigir(item.file_size == tamanho, "Tamanho inesperado")
        dados = pacote.read(item)
    exigir(sha256(dados).hexdigest() == digest, "Imagem diferente da examinada")
    return dados


def desmontar(b, trechos):
    # Carrega somente as janelas necessárias do banco 22 no disassembler.
    # Não inicia a CPU simulada. "dc" apenas lista instruções.
    comandos = []
    for inicio, fim in trechos:
        pc = inicio - deslocamento(22, 0x4000) + 0x4000
        exigir(0x4000 <= pc < pc + fim - inicio <= 0x10000, "Trecho fora do banco")
        for p in range(inicio, fim, 16):
            valores = " ".join(hex(v) for v in b[p:min(p + 16, fim)])
            comandos.append(f"set mem rom {pc+p-inicio:#x} {valores}")
        comandos.append(f"dc {pc:#x} {pc+fim-inicio-1:#x}")
    saida = subprocess.run(["s51", "-q", "-b", "-c", "-"], text=True, capture_output=True,
                           check=True, timeout=12, input="\n".join(comandos + ["quit", ""])).stdout
    return [linha.rstrip() for linha in saida.splitlines() if re.match(r"^0x\w+ +\? ", linha)]


def analisar(b):
    # MOV A,#alto / MOVX @DPTR,A / INC DPTR / MOV A,#baixo / MOVX @DPTR,A
    def gravacoes(porta):
        padrao = bytes([0x74, porta >> 8, 0xf0, 0xa3, 0x74, porta & 255, 0xf0])
        return [m.start() for m in re.finditer(re.escape(padrao), b)]

    local, = gravacoes(29808)
    saidas = gravacoes(29809)
    exigir(len(saidas) == 3, "Quantidade de referências de saída inesperada")
    exigir(b[local-62:local-55] == bytes.fromhex("7d 11 7f 04 12 13 07"), "Abertura IPv4/UDP")
    exigir(b[local-105:local-99] == bytes.fromhex("7b ff 7a 12 79 8f"), "Referência do receptor")
    exigir(b[local-3] == 0x90 and b[local+13:local+16] == bytes.fromhex("12 13 1f"), "Bind")
    exigir(b[local+28:local+31] == bytes.fromhex("02 13 0d"), "Fechamento")
    exigir(all(b[i+19:i+22] == bytes.fromhex("12 13 31") and b[i-3] == 0x90
                for i in saidas), "Destino de saída inconsistente")
    exigir(len({b[i-2:i] for i in saidas}) == 1, "Endereços de destino distintos")
    exigir(resolver(b, 0x128f)[0] == 22, "Banco do receptor")
    for entrada, nome, delta in [(0x131f, b"udp_bind(", 358), (0x1331, b"udp_output(", 279),
                                  (0x130d, b"udp_close(", 237)]:
        banco, destino = resolver(b, entrada)
        inicio = deslocamento(banco, destino)
        pos = b.rfind(b"\0", 0, b.index(nome)) + 1
        exigir(banco == 3 and b[inicio+delta:inicio+delta+6] == referencia(pos),
                f"Diagnóstico {nome!r} divergente")
    asm = desmontar(b, [(local-62, local-55), (local-3, local+16)] +
                    [(i-3, i+22) for i in saidas])
    chamadas = [int(v, 16) for linha in asm for v in re.findall(r"LCALL\s+0x(\w+)", linha)]
    exigir(chamadas.count(0x1307) == chamadas.count(0x131f) == 1 and
            chamadas.count(0x1331) == 3, "Chamadas não confirmadas pelo s51")
    print(f"  UDP 29808 em {local:#x}, UDP 29809 em", ", ".join(map(hex, saidas)))
    for linha in asm:
        if re.search(r"LCALL\s+0x13(07|1f|31)|MOV\s+A,#0x7[01]", linha):
            print(" ", linha)


def conferir_utilitario(pasta):
    # Abertura de arquivos conhecidos, sem executar nenhum componente do pacote.
    exe = abrir("utility", ".exe", 50574079, INSTALADOR)
    for m in re.finditer(rb"(data[12]\.(?:cab|hdr))\x00Disk1\\\1\x000\.0\.0\.0\x00([0-9]+)\x00", exe):
        (pasta / m[1].decode()).write_bytes(exe[m.end():m.end()+int(m[2])])
    alvo = "Easy Smart Configuration Utility.exe"
    subprocess.run(["unshield", "x", "data1.cab", alvo], check=True, timeout=20,
                   cwd=pasta, capture_output=True)
    app = (pasta / "DefaultComponent" / alvo).read_bytes()
    exigir(sha256(app).hexdigest() == APLICATIVO, "Versão do utilitário inesperada")
    pistas = {
        "pages/monitor/controller/PortStatisticsController": ["buildGetRequest", "sendBean"],
        "pages/switching/controller/PortSettingController": ["setBeanToTLVList", "sendBean"],
        "pages/switching/controller/PortSettingController$1": ["setBeanToTLVList", "sendBean"],
        "pages/Controller": ["transfer/mine.start"],
        "transfer/mine": ["transfer/From.bj", "DatagramSocket.bind"],
        "transfer/mine$1": ["transfer/I.send", "transfer/thing."],
        "transfer/I": ["transfer/From.bi", "DatagramSocket.send"],
        "transfer/thing": ["DatagramSocket.receive"],
        "transfer/From": ["sipush 29808", "sipush 29809", "Field nm:I", "Field nn:I"],
    }
    with ZipFile(BytesIO(app)) as jar:
        classes = []
        for nome in pistas:
            caminho = pasta / (nome.split("/")[-1] + ".class")
            caminho.write_bytes(jar.read("com/tplink/smb/easySmartUtility/" + nome + ".class"))
            classes.append(str(caminho))
    texto = subprocess.run(["javap", "-J-Xmx170m", "-c", "-p", *classes], check=True,
                           timeout=35, text=True, capture_output=True).stdout
    secoes = re.split(r"(?m)^.*?\bclass com\.tplink\.smb\.easySmartUtility\.", texto)
    for nome, termos in pistas.items():
        bloco, = (s for s in secoes if s.split(" ", 1)[0] == nome.replace("/", "."))
        reduzido = " ".join(bloco.split())
        exigir(all(t in reduzido for t in termos), f"Referência divergente em {nome}")
        if nome.startswith("pages/"):
            metodo = ("sendBean" if nome == "pages/Controller" else
                      "handle" if nome.endswith("$1") else "onRefresh")
            exigir(any(metodo + "(" in trecho.splitlines()[0] and
                       all(t in trecho for t in termos)
                       for trecho in bloco.split("\n\n") if trecho.strip()),
                   f"Referências fora de {nome}.{metodo}")
        if nome == "transfer/From":
            for porta, campo, getter in [(29808, "nm", "bi"), (29809, "nn", "bj")]:
                exigir(re.search(rf"sipush {porta} \d+: putstatic #\d+ // Field {campo}:I", reduzido)
                       and re.search(rf"int {getter}\(\); Code: 0: getstatic #\d+ // Field {campo}:I", reduzido),
                       f"Porta {porta} não associada ao campo e método esperados")
        print(" ", nome, "→", ", ".join(termos))


if __name__ == "__main__":
    for nome, digest in IMAGENS.items():
        print(nome)
        analisar(abrir(nome, ".bin", 1110868, digest))
    print("Easy Smart Configuration Utility 1.3.10.0")
    with tempfile.TemporaryDirectory() as tmp:
        conferir_utilitario(Path(tmp))
    print("Padrões estáticos confirmados. Sem validação de tráfego ou de sessão no switch.")
