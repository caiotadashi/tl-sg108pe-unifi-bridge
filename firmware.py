"""Leitura offline de duas imagens conhecidas do TL-SG108PE(UN) 5.0."""

from hashlib import sha256
from pathlib import Path
from zipfile import ZipFile
import re
import sys


BUILDS = {
    "484f9bdcc159c61f594be7d01a25164e516200b14b2414e7da32f434ca9102e2": "20260929 Rel.57069",
    "8be5c999e4bbc213bf4c93d2986b6ca531ea50875f55a5b338c9420f26bc4634": "20260330 Rel.42395",
}
PADRAO = Path(".analise/sg108pe.bin")
ROTAS = ("PortSettingRpm.htm", "port_setting.cgi", "PortStatisticsRpm.htm",
         "Vlan8021QRpm.htm", "Vlan8021QPvidRpm.htm", "PoeRecoveryRpm.htm")


def ler(caminho=PADRAO):
    caminho = Path(caminho)
    if caminho.suffix.lower() == ".zip":
        with ZipFile(caminho) as pacote:
            imagem, = [i for i in pacote.infolist() if i.filename.endswith(".bin")]
            if imagem.file_size != 1110868:
                raise ValueError("tamanho incompatível com o build estudado")
            codigo = pacote.read(imagem)
    else:
        codigo = caminho.read_bytes()
    if sha256(codigo).hexdigest() not in BUILDS:
        raise ValueError("build diferente. Não reutilize endereços sem refazer o mapeamento")
    return codigo


def deslocamento(banco, pc):
    if 0x1000 <= pc < 0x4000:
        return 0x14 + pc - 0x1000
    if 0x4000 <= pc <= 0xffff and 3 <= banco <= 25:
        return 0x3012 + (banco - 3) * 0xc000 + pc - 0x4000
    raise ValueError(f"endereço fora do mapa conhecido {banco:02x}:{pc:04x}")


def referencia(posicao):
    # Ponteiro genérico para constante, MOV R3,#tipo / R2,#hi / R1,#lo.
    pagina, resto = divmod(posicao - 0x3012, 0xc000)
    endereco = 0x4000 + resto
    return bytes([0x7b, 0x84 + pagina, 0x7a, endereco >> 8, 0x79, endereco & 255])


def resolver(codigo, entrada):
    inicio = deslocamento(0, entrada)
    bloco = codigo[inicio:inicio + 6]
    if bloco[0] != 0x90 or bloco[3] != 0x02:
        raise ValueError("esperava MOV DPTR,#destino e LJMP")
    destino = int.from_bytes(bloco[1:3], "big")
    troca = deslocamento(0, int.from_bytes(bloco[4:], "big"))
    if codigo[troca:troca+5] != bytes.fromhex("85 96 bb 75 96"):
        raise ValueError("seletor de banco desconhecido")
    banco = codigo[troca+5]
    return banco, destino


def rotas(codigo):
    for nome in ROTAS:
        constante = codigo.index(b"/" + nome.encode() + b"\0")
        ponteiro = referencia(constante)
        achados = list(re.finditer(re.escape(ponteiro) +
                                   rb"\x12\x2c\x99\xef\x70\x09\x90\x67\x4a\x12\x29\x50\x02(..)",
                                   codigo, re.S))
        if len(achados) != 1:
            raise ValueError(f"despacho ambíguo para {nome}")
        chamada = int.from_bytes(achados[0][1], "big")
        banco, pc = resolver(codigo, chamada)
        yield nome, chamada, banco, pc, deslocamento(banco, pc)


if __name__ == "__main__":
    imagem = ler(*sys.argv[1:])
    digest = sha256(imagem).hexdigest()
    print(f"Build {BUILDS[digest]} / SHA-256 {digest}")
    print("Rota                        Entrada  Banco:PC  Offset")
    for nome, chamada, banco, pc, pos in rotas(imagem):
        print(f"{nome:27} {chamada:04x}      {banco:02x}:{pc:04x}   0x{pos:x}")
