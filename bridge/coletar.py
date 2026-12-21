"""Move somente os campos de Port Statistics do Ardia para a pasta de entrada."""
import argparse
import fcntl
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

HERE = Path(__file__).resolve().parent
WORK = HERE.parent / ".analise" / "bridge"
STOP = WORK / "coletor.stop"
LOG = WORK / "coletor.log"


def lock():
    fp = (WORK / "coletor.lock").open("a")
    try:
        fcntl.flock(fp, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        fp.close()
        return None
    return fp


def running():
    fp = lock()
    if fp is None:
        return True
    fp.close()
    return False


def active_source():
    if not running():
        return None
    return "udp" if (WORK / "coletor.lock").read_text().strip() == "udp" else "ardia"


def background(tab):
    if running():
        sys.exit("Já existe um coletor ativo. Para trocar a aba, use --stop antes.")
    with LOG.open("w") as log:
        proc = subprocess.Popen(
            [sys.executable, str(HERE / "coletar.py"), "--tab", tab, "--watch"],
            stdin=subprocess.DEVNULL, stdout=log, stderr=log, cwd=HERE.parent,
            start_new_session=True,
        )
    for _ in range(150):
        if proc.poll() is not None:
            sys.exit("Falhou a leitura inicial. Confira a aba e a sessão no Ardia.")
        if "Oito portas lidas" in LOG.read_text():
            print("Coletor ativo. Oito portas lidas. Para parar, use --stop.")
            return
        time.sleep(0.2)
    proc.terminate()
    sys.exit("Tempo esgotado na primeira coleta.")


def stop():
    if running():
        STOP.touch()
        for _ in range(150):
            if not running():
                break
            time.sleep(0.2)
        else:
            sys.exit("O coletor ainda está ocupado.")
    print("Coletor parado.")


def script_leitura(tab, mac):
    if not re.fullmatch(r"t\d+|tab-[a-zA-Z0-9-]+", tab) or not re.fullmatch(r"(?:[0-9A-F]{2}:){5}[0-9A-F]{2}", mac):
        raise ValueError("Identificação local inválida")
    return (HERE / "read.js").read_text().replace("__LAB_TAB__", tab).replace("__LAB_MAC__", mac)


def executar_ardia(script):
    p = subprocess.run(["rtk", "proxy", "ardia", "browse", "script"], input=script,
                       capture_output=True, timeout=25, text=True, cwd=HERE.parent)
    if p.returncode:
        raise RuntimeError("Confira a sessão do Ardia, a aba e a identidade do switch.")
    # An Ardia wrapper may surround JSON with a warning. Never forward raw output.
    data = p.stdout.strip()
    if data.startswith("<<<UNTRUSTED_PAGE_CONTENT"):
        data = data.split("\n", 1)[-1].split("<<<END_UNTRUSTED_PAGE_CONTENT")[0].strip()
    return json.loads(data)


def coleta(tab, mac):
    info = executar_ardia(script_leitura(tab, mac))
    if (not isinstance(info, dict) or set(info) != {"model", "firmware", "ports"}
            or info["model"] != "TL-SG108PE 5.0"
            or info["firmware"] != "1.0.0 Build 20220531 Rel.35386"
            or not isinstance(info["ports"], list) or len(info["ports"]) != 8):
        raise ValueError("Resposta incompleta")
    counters = {"tx_good", "tx_bad", "rx_good", "rx_bad"}
    for i, port in enumerate(info["ports"], 1):
        if (not isinstance(port, dict) or set(port) != counters | {"index", "enabled", "link"}
                or type(port["index"]) is not int or port["index"] != i
                or type(port["enabled"]) is not bool
                or port["link"] not in ("Link Down", "1000Full", "100Full", "100Half", "10Full", "10Half")
                or (not port["enabled"] and port["link"] != "Link Down")
                or any(type(port[c]) is not int or not 0 <= port[c] < 2**53 for c in counters)):
            raise ValueError("Porta inválida")
    info["observed"] = int(time.time())
    info["source"] = "ardia"
    return info


def publicar(info):
    pasta = WORK / "in"
    pasta.mkdir(mode=0o700, parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(mode="w", dir=pasta, delete=False) as fp:
        json.dump(info, fp, separators=(",", ":"))
    os.replace(fp.name, pasta / "ports.json")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tab", help="aba dedicada do Ardia")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--watch", action="store_true", help="repetir a cada 45 s até Ctrl+C")
    mode.add_argument("--background", action="store_true", help="iniciar em segundo plano")
    mode.add_argument("--stop", action="store_true", help="encerrar a coleta")
    mode.add_argument("--status", action="store_true", help="verificar se há uma coleta ativa")
    args = parser.parse_args()
    os.umask(0o077)
    WORK.mkdir(mode=0o700, parents=True, exist_ok=True)
    if args.stop:
        return stop()
    if args.status:
        source = active_source()
        print({"udp": "Coletor UDP ativo.", "ardia": "Coletor web ativo (Ardia).",
               None: "Coletor parado."}[source])
        return
    if not args.tab:
        parser.error("informe a aba dedicada com --tab")
    if not (WORK / "mac").is_file():
        sys.exit("Identidade ausente. Consulte bridge/README.md.")
    if args.background:
        return background(args.tab)
    guard = lock()
    if guard is None:
        sys.exit("Já existe um coletor ativo.")
    guard.seek(0)
    guard.truncate()
    guard.write("ardia")
    guard.flush()
    STOP.unlink(missing_ok=True)
    mac = (WORK / "mac").read_text().strip().upper()
    while True:
        try:
            info = coleta(args.tab, mac)
            publicar(info)
        except (ValueError, KeyError, OSError, RuntimeError, subprocess.TimeoutExpired):
            sys.exit("Leitura interrompida. Confira a aba, a sessão do Ardia e o MAC local.")
        print("Oito portas lidas. Links ativos", [p["index"] for p in info["ports"]
              if p["link"] != "Link Down"], flush=True)
        if not args.watch:
            break
        for _ in range(45):
            if STOP.exists():
                return
            time.sleep(1)


if __name__ == "__main__":
    main()
