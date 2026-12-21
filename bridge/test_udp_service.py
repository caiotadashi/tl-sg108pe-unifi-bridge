import io
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

from . import udp_service as u


def sample(observed):
    return {
        "observed": observed, "model": "TL-SG108PE 5.0",
        "firmware": "1.0.0 Build 20220531 Rel.35386", "source": "udp",
        "ports": [
            {"index": index, "enabled": True, "link": "Link Down",
             "tx_good": 2**32 - 1, "tx_bad": 0, "rx_good": 1, "rx_bad": 0}
            for index in range(1, 9)
        ],
    }


class Ready:
    def __init__(self):
        self.buffer = io.BytesIO()

    def write(self, data):
        self.buffer.write(data)

    def flush(self):
        pass

    def close(self):
        pass


class UDPServiceTests(unittest.TestCase):
    def test_verify_requires_recent_successful_udp_publication(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(u.c, "WORK", Path(tmp)), \
             patch.object(u.c, "active_source", return_value="udp"), patch.object(u.time, "time", return_value=117):
            for folder in ("in", "public"):
                (Path(tmp) / folder).mkdir()
            (Path(tmp) / "in" / "ports.json").write_text(json.dumps(sample(115)))
            report = dict(adopted=True, stale=False, last_http=200, last_attempt=110, snapshot=sample(100))
            path = Path(tmp) / "public" / "status.json"
            path.write_text(json.dumps(report))
            with patch("builtins.print"):
                u.verify()
            for field, value in (("adopted", False), ("stale", True), ("last_http", 404),
                                 ("last_attempt", 85), ("snapshot", dict(sample(100), source="ardia"))):
                path.write_text(json.dumps({**report, field: value}))
                with self.assertRaises((u.ServiceError, ValueError)):
                    u.verify()

    def test_interactive_credentials_and_non_interactive_failure(self):
        with patch.object(u.sys.stdin, "isatty", return_value=True), \
             patch.object(u.getpass, "getpass", side_effect=["operador", " exemplo teste "]), \
             patch.object(u.subprocess, "run") as run:
            self.assertEqual(json.loads(u.credentials(False)),
                             {"username": "operador", "password": " exemplo teste "})
            run.assert_not_called()
        with patch.object(u.sys.stdin, "isatty", return_value=False):
            with self.assertRaises(u.ServiceError):
                u.credentials(False)

    def test_validation(self):
        info = sample(123)
        self.assertEqual(u.validate(json.dumps(info), 124), info)
        for field, value in (("index", True), ("index", 2), ("enabled", 1),
                             ("link", "unknown"), ("tx_good", 2**32), ("rx_bad", -1)):
            with self.subTest(field=field, value=value):
                info = sample(123)
                info["ports"][0][field] = value
                with self.assertRaises(ValueError):
                    u.validate(json.dumps(info), 124)
        with self.assertRaises(ValueError):
            u.validate(json.dumps(sample(123)), 159)
        with self.assertRaises(ValueError):
            u.validate(json.dumps(sample(123))[:-1] + ', "observed": 123}', 124)

    def test_initial_publication_requires_two_samples(self):
        now = int(time.time())
        for observations in ([now - 15], [now - 2, now], [now - 15, now]):
            read_fd, write_fd = os.pipe()
            with os.fdopen(write_fd, "wb") as writer:
                for timestamp in observations:
                    writer.write(json.dumps(sample(timestamp)).encode() + b"\n")
            with self.subTest(observations=observations), os.fdopen(read_fd, "rb") as stream:
                ready = Ready()
                with patch.object(u.c, "publicar") as publish:
                    with self.assertRaises((u.ServiceError, ValueError)):
                        u.consume(stream, ready, lambda: False)
                if observations == [now - 15, now]:
                    publish.assert_called_once_with(sample(now))
                    self.assertEqual(ready.buffer.getvalue(), u.READY)
                else:
                    publish.assert_not_called()
                    self.assertEqual(ready.buffer.getvalue(), b"")

    def test_reconnection_requires_a_fresh_pair(self):
        observations = [100, 115, 180, 195]
        read_fd, write_fd = os.pipe()
        with os.fdopen(write_fd, "wb") as writer:
            for timestamp in observations:
                writer.write(json.dumps(sample(timestamp)).encode() + b"\n")
        with os.fdopen(read_fd, "rb") as stream, \
             patch.object(u.time, "time", side_effect=observations), \
             patch.object(u.c, "publicar") as publish:
            with self.assertRaises(u.ServiceError):
                u.consume(stream, Ready(), lambda: False)
            self.assertEqual([call.args[0]["observed"] for call in publish.call_args_list],
                             [115, 195])

    def test_stop_cleans_worker_and_releases_lock(self):
        for use_signal in (False, True):
            with self.subTest(use_signal=use_signal), tempfile.TemporaryDirectory() as temp:
                work = Path(temp)
                stop = work / "coletor.stop"
                workers = []
                original_popen = subprocess.Popen
                ready = Ready()
                started = threading.Event()

                def spawn(_command, **kwargs):
                    worker = original_popen([sys.executable, "-c",
                        "import sys,time; sys.stdin.buffer.read(); time.sleep(60)"], **kwargs)
                    workers.append(worker)
                    started.set()
                    return worker

                def stop_worker():
                    if started.wait(3):
                        if use_signal:
                            signal.raise_signal(signal.SIGTERM)
                        else:
                            stop.touch()

                stopper = threading.Thread(target=stop_worker)
                handler = signal.getsignal(signal.SIGTERM)
                stopper.start()
                try:
                    with patch.object(u.c, "WORK", work), patch.object(u.c, "STOP", stop), \
                         patch.object(u.sys, "stdin", io.TextIOWrapper(io.BytesIO(b'{}'))), \
                         patch.object(u.sys, "stdout", type("Output", (), {"buffer": ready})()), \
                         patch.object(u.subprocess, "Popen", side_effect=spawn):
                        u.supervise()
                        self.assertFalse(u.c.running())
                finally:
                    stopper.join()
                    signal.signal(signal.SIGTERM, handler)
                self.assertEqual(len(workers), 1)
                self.assertIsNotNone(workers[0].poll())
                self.assertEqual((work / "coletor.lock").read_text(), "")
                self.assertEqual(ready.buffer.getvalue(), b"")


if __name__ == "__main__":
    unittest.main()
