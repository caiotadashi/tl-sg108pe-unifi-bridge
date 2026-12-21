import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from bridge import coletar


class TestCollector(unittest.TestCase):
    def setUp(self):
        self.mac = "02:00:00:00:00:01"
        self.data = {
            "model": "TL-SG108PE 5.0",
            "firmware": "1.0.0 Build 20220531 Rel.35386",
            "ports": [dict(index=i, enabled=True, link="1000Full" if i == 8 else "Link Down",
                           tx_good=i, rx_good=i, tx_bad=0, rx_bad=0) for i in range(1, 9)]
        }

    @patch.object(coletar.subprocess, "run")
    def test_collect(self, run):
        run.return_value.returncode = 0
        run.return_value.stdout = ("<<<UNTRUSTED_PAGE_CONTENT>>>\n" + json.dumps(self.data) +
                                   "\n<<<END_UNTRUSTED_PAGE_CONTENT>>>")
        read = coletar.coleta("t100", self.mac)
        with TemporaryDirectory() as tmp, patch.object(coletar, "WORK", Path(tmp)):
            coletar.publicar(read)
            saved = Path(tmp) / "in" / "ports.json"
            self.assertEqual(saved.stat().st_mode & 0o777, 0o600)
            self.assertNotIn(self.mac, saved.read_text())
            self.assertEqual(json.loads(saved.read_text())["ports"], self.data["ports"])
            with coletar.lock():
                self.assertTrue(coletar.running())
            self.assertFalse(coletar.running())

    @patch.object(coletar.subprocess, "run")
    def test_reject(self, run):
        with self.assertRaises(ValueError):
            coletar.coleta("t100 with spaces", self.mac)
        run.assert_not_called()
        run.return_value.returncode = 0
        for extra in (dict(index=3), dict(secret="hidden"), dict(rx_good=-1),
                      dict(enabled=1), dict(link="unknown")):
            modified = self.data["ports"].copy()
            modified[0] = dict(modified[0], **extra)
            run.return_value.stdout = json.dumps(dict(self.data, ports=modified))
            with self.assertRaises(ValueError):
                coletar.coleta("t100", self.mac)
        run.return_value.returncode = 1
        with self.assertRaises(RuntimeError):
            coletar.coleta("t100", self.mac)
