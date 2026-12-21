"""Compara dois arquivos locais da área principal de U3, sem acessar um gravador."""

import argparse
import hashlib
import stat
from pathlib import Path


CAPACIDADE = 2 * 1024 * 1024
MODELO = b"TL-SG108PE 5.0\0"
# Hipótese com base nos pacotes da V5. Rel.35386 equivale a 09:49:46.
MARCA_BUILD = b"May 31 2022\0" b"09:49:46\0"


def ler(arquivo: Path) -> tuple[tuple[int, int], bytes]:
    info = arquivo.lstat()
    if not stat.S_ISREG(info.st_mode):
        raise ValueError("use um arquivo regular, sem link simbólico")
    if info.st_size != CAPACIDADE:
        raise ValueError(f"tamanho de {info.st_size} bytes, esperados {CAPACIDADE}")
    with arquivo.open("rb") as entrada:
        dados = entrada.read(CAPACIDADE + 1)
    if len(dados) != CAPACIDADE:
        raise ValueError("o tamanho mudou durante a leitura")
    return (info.st_dev, info.st_ino), dados


def conferir(primeira: Path, segunda: Path) -> tuple[str, bool, bool]:
    id_a, a = ler(primeira)
    id_b, b = ler(segunda)
    if id_a == id_b:
        raise ValueError("o mesmo arquivo foi indicado duas vezes")
    hash_a = hashlib.sha256(a).hexdigest()
    hash_b = hashlib.sha256(b).hexdigest()
    if a != b:
        raise ValueError(f"leituras diferentes. SHA-256 A {hash_a} e B {hash_b}")
    if a.count(a[:1]) == CAPACIDADE:
        raise ValueError("a leitura inteira contém um único valor")
    if a[:CAPACIDADE // 2] == a[CAPACIDADE // 2:]:
        raise ValueError("metades idênticas, possível espelhamento ou repetição")
    return hash_a, MODELO in a, MARCA_BUILD in a


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("primeira", type=Path)
    parser.add_argument("segunda", type=Path)
    args = parser.parse_args()
    try:
        digest, modelo, build = conferir(args.primeira, args.segunda)
    except (ValueError, OSError) as erro:
        parser.exit(1, f"Comparação recusada. {erro}\n")
    print(f"Leituras idênticas de {CAPACIDADE} bytes. SHA-256 de ambas {digest}")
    print("Comparar arquivos não comprova recuperação nem autoriza gravação.")
    if not modelo:
        print("Falta o texto esperado do modelo TL-SG108PE 5.0.")
    if not build:
        print("Faltam os indícios de data e hora do build 20220531 Rel.35386.")
    if not (modelo and build):
        print("Origem a investigar. O formato da versão instalada ainda é desconhecido.")
        return 2
    print("Encontrados indícios do modelo e do build esperados. Conferir o mapa em separado.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
