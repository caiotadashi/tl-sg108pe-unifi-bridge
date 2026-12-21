"""Execução parcial do 8051. Todos os registradores de PHY são simulados em RAM."""

import sys
from firmware import deslocamento, ler, resolver


class Cpu:
    """Subconjunto necessário para as funções estudadas, sem boot, rede ou interrupções."""

    def __init__(self, codigo):
        self.codigo = codigo
        self.ram = bytearray(256)  # R0..7, acumulador, B e demais endereços diretos
        self.x = bytearray(65536)
        self.pilha = []
        self.passos = 0
        self.carry = 0

    @property
    def dptr(self):
        return self.ram[0x82] + 256*self.ram[0x83]

    @dptr.setter
    def dptr(self, valor):
        self.ram[0x82:0x84] = (valor & 65535).to_bytes(2, "little")

    def byte(self):
        valor = self.codigo[deslocamento(self.banco, self.pc)]
        self.pc += 1
        return valor

    def relativo(self, condicao):
        delta = self.byte()
        if condicao:
            self.pc += delta if delta < 128 else delta - 256

    def executar(self, entrada, interceptar, limite=8000):
        self.banco, self.pc = resolver(self.codigo, entrada)
        r = self.ram
        chamadas = []
        for _ in range(limite):
            self.passos += 1
            op = self.byte()
            a = r[0xe0]
            i = op & 7
            if op == 0x22:  # RET
                if not chamadas:
                    if self.pilha:
                        raise RuntimeError("pilha não balanceada")
                    return
                self.banco, self.pc = chamadas.pop()
            elif op in (0x02, 0x12):
                alvo = (self.byte() << 8) | self.byte()
                if op == 0x12:
                    if interceptar(self, alvo):
                        continue
                    chamadas.append((self.banco, self.pc))
                self.pc = alvo
            elif op == 0x90:
                self.dptr = (self.byte() << 8) | self.byte()
            elif op == 0xa3:
                self.dptr += 1
            elif op == 0xe0:
                r[0xe0] = self.x[self.dptr]
            elif op == 0xf0:
                self.x[self.dptr] = a
            elif op in (0x74, 0xe5, 0xe4):
                r[0xe0] = 0 if op == 0xe4 else (self.byte() if op == 0x74 else r[self.byte()])
            elif op == 0xf5:
                r[self.byte()] = a
            elif op == 0x75:
                destino = self.byte()
                r[destino] = self.byte()
            elif op == 0x85:
                fonte = self.byte()
                r[self.byte()] = r[fonte]
            elif 0x78 <= op <= 0x7f:
                r[i] = self.byte()
            elif 0x88 <= op <= 0x8f:
                r[self.byte()] = r[i]
            elif 0xa8 <= op <= 0xaf:
                r[i] = r[self.byte()]
            elif 0xe8 <= op <= 0xef:
                r[0xe0] = r[i]
            elif 0xf8 <= op <= 0xff:
                r[i] = a
            elif op in (0xc0, 0xd0):
                reg = self.byte()
                if op == 0xc0:
                    self.pilha.append(r[reg])
                else:
                    r[reg] = self.pilha.pop()
            elif op in (0x40, 0x50, 0x60, 0x70, 0x80):
                self.relativo({0x40: self.carry, 0x50: not self.carry, 0x60: a == 0,
                               0x70: a != 0, 0x80: True}[op])
            elif op == 0xb4 or 0xb8 <= op <= 0xbf:
                valor, contra = (a if op == 0xb4 else r[i]), self.byte()
                self.carry = int(valor < contra)
                self.relativo(valor != contra)
            elif op == 0xc3:
                self.carry = 0
            elif op in (0x44, 0x54, 0x64):
                n = self.byte()
                r[0xe0] = {0x44: a | n, 0x54: a & n, 0x64: a ^ n}[op]
            elif op in (0x42, 0x45):
                destino = self.byte()
                r[destino if op == 0x42 else 0xe0] = a | r[destino]
            elif 0x48 <= op <= 0x4f:
                r[0xe0] = a | r[i]
            elif op == 0xa4:
                valor = a * r[0xf0]
                r[0xe0], r[0xf0], self.carry = valor & 255, valor >> 8, 0
            elif (op in (0x24, 0x34, 0x94) or 0x28 <= op <= 0x2f
                  or 0x38 <= op <= 0x3f or 0x98 <= op <= 0x9f):
                operando = self.byte() if op & 15 == 4 else r[i]
                valor = a - operando - self.carry if op >= 0x90 else (
                    a + operando + (self.carry if op >= 0x30 else 0))
                r[0xe0], self.carry = valor & 255, int(not 0 <= valor <= 255)
            else:
                raise NotImplementedError(f"opcode {op:02x} em {self.banco:02x}:{self.pc-1:04x}")
        raise RuntimeError("limite de instruções atingido")


class Bancada:
    """Executa os acessores de estado administrativo contra oito PHYs fictícios."""

    def __init__(self, codigo):
        self.cpu = Cpu(codigo)
        self.registros = [0x1000] * 8  # estado inicial artificial
        self.escritas = []
        x = self.cpu.x
        x[0x90c9] = 1  # subsistema inicializado
        x[0x90cd] = 8
        x[0x90d2:0x90d5] = b"\x01\x40\x00"  # tabela fictícia em XDATA
        for i in range(8):
            x[0x4001 + 4*i:0x4005 + 4*i] = i.to_bytes(4, "big")
            # O teste do firmware aceita uma entrada de tipo zero na tabela.
            x[0x4101 + 2*i:0x4103 + 2*i] = b"\x00\x00"

    def simular_phy(self, cpu, alvo):
        if alvo not in (0x1985, 0x198b):
            return False
        indice = int.from_bytes(cpu.ram[4:8], "big")
        if not 0 <= indice < 8:
            raise ValueError("PHY fora da bancada")
        if alvo == 0x198b:
            assert cpu.x[0x67fc:0x6800] == bytes(4)
            assert cpu.x[0x6800] == 1
            endereco = int.from_bytes(cpu.x[0x6801:0x6803], "big")
            cpu.x[endereco:endereco+4] = self.registros[indice].to_bytes(4, "big")
        else:
            assert cpu.x[0x67fb:0x67ff] == bytes(4)
            valor = int.from_bytes(cpu.x[0x67ff:0x6803], "big")
            self.registros[indice] = valor
            self.escritas.append((indice, valor))
        cpu.ram[6:8] = b"\0\0"
        return True

    def executar(self, porta, estado=None):
        if not 1 <= porta <= 8:
            raise ValueError("a porta deve estar entre 1 e 8")
        cpu = self.cpu
        cpu.ram[7] = porta - 1  # hipótese de mapeamento linear para a bancada
        if estado is None:
            cpu.x[0x3000] = 0xff
            cpu.ram[1:4] = b"\x00\x30\x01"
            cpu.executar(0x1a45, self.simular_phy)
        else:
            cpu.ram[5] = estado
            cpu.executar(0x1a3f, self.simular_phy)
        if cpu.ram[6] or cpu.ram[7]:
            raise ValueError(f"retorno do firmware {cpu.ram[6:8].hex()}")
        if estado is None:
            if cpu.x[0x3000] not in (0, 1):
                raise RuntimeError("estado inválido")
            return bool(cpu.x[0x3000])


if __name__ == "__main__":
    lab = Bancada(ler(*sys.argv[1:]))
    for porta in range(1, 9):
        anteriores = lab.registros.copy()
        antes = lab.executar(porta)
        lab.executar(porta, 0)
        durante = lab.executar(porta)
        lab.executar(porta, 1)
        depois = lab.executar(porta)
        if (antes, durante, depois) != (True, False, True):
            raise RuntimeError(f"falha na transição da porta {porta}")
        if lab.escritas[-2:] != [(porta - 1, 0x1800), (porta - 1, 0x1200)]:
            raise RuntimeError(f"escrita inesperada na porta {porta}")
        anteriores[porta - 1] = 0x1200
        if lab.registros != anteriores:
            raise RuntimeError("outra porta mudou de estado")
        print(f"Porta lógica {porta} em RAM: {antes} -> {durante} -> {depois}")
    print(f"{lab.cpu.passos} instruções, {len(lab.escritas)} escritas simuladas")
