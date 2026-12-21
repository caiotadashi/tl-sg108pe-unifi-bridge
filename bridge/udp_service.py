"""Inicia e supervisiona a coleta UDP da bridge."""
import argparse
import getpass
import json
import os
import selectors
import signal
import subprocess
import sys
import time
import warnings

from . import coletar as c

KEYCHAIN_SERVICE = "tl-sg108pe-bridge.192.168.1.3"
WORKER = c.HERE / "udp" / "worker.mjs"
READY = b"ready\n"
START_TIMEOUT = 75
MAX_LINE = 8192
EVENTS = {
    b"!identity": "Identidade conferida.",
    b"!authenticated": "Sessão UDP autenticada.",
    b"!ports_timeout": "Sem resposta à leitura do estado das portas.",
    b"!stats_timeout": "Sem resposta à leitura dos contadores.",
    b"!offline": "Transporte indisponível. Aguardando nova verificação.",
}
EXIT_MESSAGES = {
    20: "Login UDP recusado ou inválido. Sem repetição.",
    21: "Identidade ou conteúdo UDP inválido.",
    22: "Falha de comunicação UDP.",
    23: "Falha de preparação do leitor UDP.",
    24: "Pedido de sessão inválido ou recusado antes do envio da credencial.",
    25: "Login UDP expirou sem datagramas do destino. Sem repetição.",
    26: "Login UDP expirou com datagramas, sem resposta válida. Sem repetição.",
    27: "Pedido de sessão expirou antes do envio da credencial.",
}
COUNTERS = {"tx_good", "tx_bad", "rx_good", "rx_bad"}
LINKS = ("Link Down", "1000Full", "100Full", "100Half", "10Full", "10Half")


class ServiceError(Exception):
    pass


def verify():
    """Check the last completed UniFi cycle without querying the switch."""
    if c.active_source() != "udp":
        raise ServiceError("Coletor UDP inativo.")
    now = int(time.time())
    report = json.loads((c.WORK / "public" / "status.json").read_bytes())
    if (not isinstance(report, dict) or report.get("adopted") is not True
            or report.get("stale") is not False or report.get("last_http") != 200
            or type(report.get("last_attempt")) is not int
            or not 0 <= now - report["last_attempt"] <= 25):
        raise ServiceError("Sem anúncio recente aceito pelo UniFi.")
    latest = validate((c.WORK / "in" / "ports.json").read_bytes(), now)
    sent = validate(json.dumps(report.get("snapshot")), now)
    if (sent["observed"] > latest["observed"] or sent["observed"] > report["last_attempt"]
            or (sent["observed"] == latest["observed"] and sent != latest)):
        raise ServiceError("Amostras do coletor e do painel inconsistentes.")
    print(f'UDP ativo. Oito portas. Amostra de {now - sent["observed"]} s. UniFi adotado, HTTP 200.')


def unique_fields(items):
    result = dict(items)
    if len(result) != len(items):
        raise ValueError("Campo duplicado")
    return result


def validate(line, now):
    info = json.loads(line, object_pairs_hook=unique_fields)
    if (not isinstance(info, dict) or set(info) != {"model", "firmware", "ports", "observed", "source"}
            or info["model"] != "TL-SG108PE 5.0"
            or info["firmware"] != "1.0.0 Build 20220531 Rel.35386"
            or info["source"] != "udp"
            or type(info["observed"]) is not int
            or not int(now) - 35 <= info["observed"] <= int(now) + 2
            or not isinstance(info["ports"], list) or len(info["ports"]) != 8):
        raise ValueError("Amostra inválida")
    for index, port in enumerate(info["ports"], 1):
        if (not isinstance(port, dict) or set(port) != COUNTERS | {"index", "enabled", "link"}
                or type(port["index"]) is not int or port["index"] != index
                or type(port["enabled"]) is not bool or port["link"] not in LINKS
                or (not port["enabled"] and port["link"] != "Link Down")
                or any(type(port[name]) is not int or not 0 <= port[name] < 2**32 for name in COUNTERS)):
            raise ValueError("Porta inválida")
    return info


def credentials(keychain):
    if not sys.stdin.isatty():
        raise ServiceError("Use um terminal interativo.")
    with warnings.catch_warnings():
        warnings.simplefilter("error", getpass.GetPassWarning)
        username = getpass.getpass("Usuário do switch (oculto): ")
        if not keychain:
            password = getpass.getpass("Senha do switch: ")
    if keychain:
        proc = subprocess.run(
            ["/usr/bin/security", "find-generic-password", "-s", KEYCHAIN_SERVICE, "-a", username, "-w"],
            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            timeout=15, check=True,
        )
        password = proc.stdout.removesuffix(b"\n").decode("utf-8")
    if not username or not password or max(len(username), len(password)) > 1024:
        raise ServiceError("Credencial ausente ou inválida.")
    return json.dumps({"username": username, "password": password}, ensure_ascii=False).encode()


def consume(stream, ready, stopped):
    pending = b""
    previous = None
    with selectors.DefaultSelector() as selector:
        selector.register(stream, selectors.EVENT_READ)
        while not stopped():
            if not selector.select(0.25):
                continue
            chunk = os.read(stream.fileno(), MAX_LINE)
            if not chunk:
                if stopped():
                    return
                raise ServiceError("Leitor UDP encerrou.")
            pending += chunk
            while b"\n" in pending and not stopped():
                line, pending = pending.split(b"\n", 1)
                if len(line) > MAX_LINE:
                    raise ValueError("Amostra excede limite")
                if line in EVENTS:
                    print(time.strftime("%H:%M:%S"), EVENTS[line], file=sys.stderr, flush=True)
                    if line == b"!authenticated":
                        previous = None
                    continue
                info = validate(line, time.time())
                observed = info["observed"]
                if previous is not None and observed - previous < 10:
                    raise ValueError("Intervalo inválido")
                if previous is not None and observed - previous <= 35:
                    if stopped():
                        return
                    c.publicar(info)
                    if ready:
                        ready.write(READY)
                        ready.flush()
                        ready.close()
                        ready = None
                        print("Coleta UDP ativa.", file=sys.stderr, flush=True)
                previous = observed
            if len(pending) > MAX_LINE:
                raise ValueError("Amostra excede limite")


def supervise():
    ending = False

    def request_stop(_signum, _frame):
        nonlocal ending
        ending = True

    def stopped():
        return ending or c.STOP.exists()

    signal.signal(signal.SIGTERM, request_stop)
    guard = c.lock()
    if guard is None:
        raise ServiceError("Já existe um coletor ativo.")
    with guard:
        if (c.WORK / "porta3.pendente").exists():
            raise ServiceError("Há uma reversão pendente na porta 3.")
        guard.seek(0)
        guard.truncate()
        guard.write("udp")
        guard.flush()
        proc = None
        try:
            c.STOP.unlink(missing_ok=True)
            secret = sys.stdin.buffer.read(8193)
            if not secret or len(secret) > 8192 or stopped():
                raise ServiceError("Inicialização UDP cancelada.")
            proc = subprocess.Popen(
                ["node", str(WORKER)], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL, cwd=c.HERE.parent,
            )
            with proc.stdin:
                proc.stdin.write(secret)
            del secret
            with proc.stdout:
                consume(proc.stdout, sys.stdout.buffer, stopped)
        finally:
            if proc is not None:
                if proc.poll() is None:
                    proc.terminate()
                try:
                    proc.wait(timeout=2)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
                if proc.returncode in EXIT_MESSAGES:
                    print(EXIT_MESSAGES[proc.returncode], file=sys.stderr, flush=True)
            guard.seek(0)
            guard.truncate()
        print("Coleta UDP encerrada.", file=sys.stderr, flush=True)


def launch(secret):
    with (c.WORK / "udp.log").open("a") as log:
        print(time.strftime("%Y-%m-%d %H:%M:%S"), "Iniciando coletor UDP.", file=log, flush=True)
        proc = subprocess.Popen(
            [sys.executable, "-m", "bridge.udp_service", "--supervisor"],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=log,
            cwd=c.HERE.parent, start_new_session=True,
        )
    started = False
    try:
        with proc.stdin:
            proc.stdin.write(secret)
        with proc.stdout, selectors.DefaultSelector() as selector:
            selector.register(proc.stdout, selectors.EVENT_READ)
            started = bool(selector.select(START_TIMEOUT)) and proc.stdout.readline() == READY
        if not started:
            raise ServiceError("Falhou a primeira coleta UDP. Confira .analise/bridge/udp.log.")
    finally:
        if not started:
            proc.terminate()
            try:
                proc.wait(timeout=4)
            except subprocess.TimeoutExpired:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
    print("Coletor UDP ativo. Oito portas lidas.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--terminal", action="store_true", help="solicitar a senha no terminal")
    mode.add_argument("--chaves", action="store_true", help="buscar a senha no Chaves do macOS")
    mode.add_argument("--verify", action="store_true", help="conferir o último ciclo da bridge")
    mode.add_argument("--supervisor", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    os.umask(0o077)
    try:
        c.WORK.mkdir(mode=0o700, parents=True, exist_ok=True)
        if args.verify:
            verify()
            return
        if args.supervisor:
            supervise()
            return
        if c.running():
            raise ServiceError("Já existe um coletor ativo.")
        if (c.WORK / "porta3.pendente").exists():
            raise ServiceError("Há uma reversão pendente na porta 3.")

        def cancel(_signum, _frame):
            raise KeyboardInterrupt

        signal.signal(signal.SIGTERM, cancel)
        launch(credentials(args.chaves))
    except ServiceError as error:
        print(error, file=sys.stderr)
        return 1
    except (OSError, ValueError, RecursionError, EOFError, subprocess.SubprocessError,
            getpass.GetPassWarning, KeyboardInterrupt):
        print("Inicialização ou coleta UDP interrompida.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
