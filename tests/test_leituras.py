import hashlib
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from conferir_leituras import CAPACIDADE, conferir


class LeiturasTest(unittest.TestCase):
    def setUp(self):
        pasta = tempfile.TemporaryDirectory()
        self.addCleanup(pasta.cleanup)
        self.a = Path(pasta.name) / "a.bin"
        self.b = Path(pasta.name) / "b.bin"

    def par(self, dados):
        self.a.write_bytes(dados)
        self.b.write_bytes(dados)

    def executar(self):
        script = Path(__file__).resolve().parents[1] / "conferir_leituras.py"
        return subprocess.run([sys.executable, str(script), str(self.a), str(self.b)],
                              capture_output=True, text=True, timeout=10)

    def test_compativeis_sem_exibir_conteudo(self):
        dados = b"privado\0TL-SG108PE 5.0\0May 31 2022\0" b"09:49:46\0"
        dados = dados.ljust(2_097_152, b"\xff")
        self.par(dados)
        resultado = self.executar()
        self.assertEqual(resultado.returncode, 0, resultado.stderr)
        self.assertIn(hashlib.sha256(dados).hexdigest(), resultado.stdout)
        self.assertNotIn("privado", resultado.stdout + resultado.stderr)
        self.assertEqual(self.a.read_bytes(), dados)
        self.assertEqual(self.b.read_bytes(), dados)

    def test_build_diferente(self):
        self.par(b"TL-SG108PE 5.0\0Sep 30 2022\0" b"10:02:41\0".ljust(CAPACIDADE, b"\0"))
        self.assertEqual(conferir(self.a, self.b)[1:], (True, False))
        self.assertEqual(self.executar().returncode, 2)

    def test_modelo_ausente(self):
        self.par(b"May 31 2022\0" b"09:49:46\0".ljust(CAPACIDADE, b"\xff"))
        self.assertEqual(conferir(self.a, self.b)[1:], (False, True))
        self.assertEqual(self.executar().returncode, 2)

    def test_diferenca_no_ultimo_byte(self):
        self.par(b"inicio".ljust(CAPACIDADE, b"\xff"))
        self.b.write_bytes(self.a.read_bytes()[:-1] + b"\xfe")
        with self.assertRaisesRegex(ValueError, "leituras diferentes"):
            conferir(self.a, self.b)
        self.assertEqual(self.executar().returncode, 1)

    def test_tamanhos_incorretos(self):
        for tamanho in (0, 2335, 1_110_868, CAPACIDADE - 1, CAPACIDADE + 1):
            with self.subTest(tamanho=tamanho):
                self.par(bytes(tamanho))
                with self.assertRaisesRegex(ValueError, "tamanho"):
                    conferir(self.a, self.b)

    def test_constante_ou_espelhada(self):
        for padrao in (b"\0", b"\xff", b"\x77", b"\xaa\x55"):
            with self.subTest(padrao=padrao):
                self.par(padrao * (CAPACIDADE // len(padrao)))
                with self.assertRaisesRegex(ValueError, "único valor|espelhamento"):
                    conferir(self.a, self.b)

    def test_mesmo_arquivo_e_hardlink(self):
        self.a.write_bytes(bytes(CAPACIDADE))
        os.link(self.a, self.b)
        for segunda in (self.a, self.b):
            with self.assertRaisesRegex(ValueError, "mesmo arquivo"):
                conferir(self.a, segunda)

    def test_link_simbolico_e_diretorio(self):
        self.a.write_bytes(bytes(CAPACIDADE))
        self.b.symlink_to(self.a)
        for segunda in (self.b, self.a.parent):
            with self.assertRaisesRegex(ValueError, "arquivo regular"):
                conferir(self.a, segunda)
