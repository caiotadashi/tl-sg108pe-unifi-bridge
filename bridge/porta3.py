"""Ciclo supervisionado, restrito ao estado administrativo da porta 3 da bancada."""
import argparse
import json
import os
import signal
import sys
import time

from . import coletar as c


STATUS = c.WORK / "public" / "status.json"
PENDING = c.WORK / "porta3.pendente"
LOG = c.WORK / "porta3.log"
UNIT = "02:54:50:10:80:05"
ARM_SECONDS = 90
OFF_SECONDS = 60


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def note(message):
    line = time.strftime("%Y-%m-%d %H:%M:%S ") + message
    print(line, flush=True)
    with LOG.open("a") as f:
        print(line, file=f, flush=True)


def profile(st, now):
    require(st["virtual_mac"] == UNIT and st["adopted"] is True and st["stale"] is False
            and st["last_http"] == 200 and 0 <= now - st["last_attempt"] <= 25
            and 0 <= now - st["snapshot"]["observed"] <= 90, "Sessão ou leitura vencida.")
    run, seq = st["bridge_run"], st["profile_seq"]
    require(isinstance(run, str) and run.isdecimal() and type(seq) is int and seq >= 0,
            "Sessão sem sequência.")
    v = st["virtual"]
    require(isinstance(v, dict) and v["invalid"] is False and v["protected"] is False
            and (st["plan"] is None or st["plan"] == v), "Pedido divergente ou recusado.")
    pair = (v["enable"], v["disable"])
    require(pair in (([], []), ([3], []), ([], [3])), "O perfil inclui outra porta.")
    return run, seq, pair == ([], [3])


def read_event():
    return profile(json.loads(STATUS.read_text()), int(time.time()))


def transition(initial, event):
    run, seq, disabled = initial
    if event == initial:
        return False
    require(event == (run, seq + 1, not disabled),
            "Troca de sessão, salto de sequência ou pedido inesperado.")
    return True


class Switch:
    def __init__(self, tab):
        self.tab = tab
        self.mac = (c.WORK / "mac").read_text().strip().upper()
        self.last_read = 0

    def settings(self, operation):
        require(operation in ("inspect", "disable", "restore", "preview"), "Ação inválida.")
        body, marker, _ = c.script_leitura(self.tab, self.mac).partition("// PORT3_VERIFIED_HOOK")
        require(marker, "Verificação de identidade ausente.")
        script = (c.HERE / "porta3.js").read_text().replace("__PORT3_MODE__", operation)
        result = c.executar_ardia(body + script)
        allowed = ("restore", "already-enabled") if operation == "restore" else (operation,)
        rows = result["rows"]
        require(result["action"] in allowed and len(rows) == 8 and
                all(len(row) == 6 and row[0] == f"Port {i}" for i, row in enumerate(rows, 1)),
                "Não foi possível confirmar o formulário.")
        return rows

    def sample(self, disabled):
        data = c.coleta(self.tab, self.mac)
        c.publicar(data)
        self.last_read = time.monotonic()
        ports = data["ports"]
        require(ports[2]["enabled"] is not disabled and ports[2]["link"] == "Link Down",
                "Estado inesperado na porta 3 em Port Statistics.")
        require(ports[7]["enabled"] and ports[7]["link"] == "1000Full"
                and all(p["link"] == "Link Down" for p in ports[:7]),
                "O caminho de gestão ou os links mudaram.")

    def wait_event(self, previous, deadline):
        while time.monotonic() < deadline:
            require(not c.STOP.exists(), "Parada solicitada.")
            event = read_event()
            if transition(previous, event):
                return event
            if time.monotonic() - self.last_read >= 28:
                self.sample(previous[2])
            time.sleep(0.4)
        raise RuntimeError("Tempo de espera do UniFi esgotado.")

    def verify(self, baseline, disabled):
        rows = self.settings("inspect")
        expected = "Disabled" if disabled else "Enabled"
        require(rows[2][1] == expected, "Estado divergente em Port Setting.")
        require(rows[:2] + rows[3:] == baseline[:2] + baseline[3:], "Outra porta mudou.")
        require(rows[2][2:] == baseline[2][2:], "Parâmetros da porta 3 divergentes.")
        self.sample(disabled)
        note(f"Port Setting e Port Statistics confirmaram porta 3 {expected}, porta 8 1000Full.")

    def restore(self, baseline):
        # A forma de retorno independe do Docker e do UniFi. A ação só
        # seleciona Enable se o painel mostrar explicitamente Disabled.
        for attempt in range(2):
            try:
                self.settings("restore")
                self.verify(baseline, False)
                PENDING.unlink()
                return
            except Exception:
                if attempt:
                    raise RuntimeError("Reativação não confirmada. Verifique a porta 3 no TP-Link.")
                time.sleep(1)

    def cycle(self, check_only):
        require(not PENDING.exists(), "Há uma reversão pendente. Use --restore.")
        baseline = self.settings("preview")
        self.sample(False)
        start = read_event()
        require(not start[2], "Desativação anterior ignorada. Volte a porta 3 virtual para Active.")
        note("Pré-teste aprovado. Porta 3 habilitada sem link. Porta 8 em 1000Full.")
        if check_only:
            return
        note("Aguardando um novo Disabled do UniFi para a porta 3 por até 90 s.")
        off = self.wait_event(start, time.monotonic() + ARM_SECONDS)
        self.sample(False)
        require(read_event() == off and not c.STOP.exists(), "Pedido retirado.")
        note("Recebido Disabled para a porta 3. Preparando a reversão.")
        with PENDING.open("x") as f:
            json.dump(baseline, f)
            f.flush()
            os.fsync(f.fileno())
        try:
            deadline = time.monotonic() + OFF_SECONDS
            require(read_event() == off and not c.STOP.exists(), "Pedido retirado.")
            self.settings("disable")
            self.verify(baseline, True)
            note("Aguardando Active da porta 3. Retorno automático se o prazo vencer.")
            self.wait_event(off, deadline)
            note("Recebido Active da porta 3 pelo UniFi.")
        finally:
            self.restore(baseline)
        note("Ciclo físico concluído. Controle físico desarmado.")


def interrupt(*_):
    raise InterruptedError("Interrupção solicitada.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tab", required=True)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true", help="validar sem aplicar mudanças")
    mode.add_argument("--cycle", action="store_true", help="aceitar um ciclo pela interface UniFi")
    mode.add_argument("--restore", action="store_true", help="repetir uma reativação pendente")
    args = parser.parse_args()
    os.umask(0o077)
    sw = Switch(args.tab)
    c.script_leitura(args.tab, sw.mac)
    source = c.active_source()
    require(source != "udp", "Coletor UDP em leitura. Encerre-o antes do ensaio web supervisionado.")
    resume = source == "ardia"
    if resume:
        c.stop()
    guard = c.lock()
    require(guard is not None, "A aba está em uso.")
    try:
        c.STOP.unlink(missing_ok=True)
        signal.signal(signal.SIGTERM, interrupt)
        signal.signal(signal.SIGHUP, interrupt)
        if args.restore:
            require(PENDING.exists(), "Sem reversão pendente.")
            sw.restore(json.loads(PENDING.read_text()))
        else:
            sw.cycle(args.check)
    finally:
        guard.close()
        if resume and not c.STOP.exists():
            c.background(args.tab)


if __name__ == "__main__":
    try:
        main()
    except (Exception, KeyboardInterrupt) as error:
        if PENDING.exists():
            print("ATENÇÃO — reativação pendente. Confira a porta 3 no TP-Link.", file=sys.stderr)
        sys.exit(str(error) if isinstance(error, RuntimeError) else "Ciclo interrompido. Verifique a bancada.")
