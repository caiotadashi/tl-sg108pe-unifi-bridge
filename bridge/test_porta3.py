import copy
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, patch

from bridge import porta3 as p


class TestGate(unittest.TestCase):
    def test_profile(self):
        profile = dict(enable=[], disable=[], invalid=False, protected=False, unsupported=True)
        s = dict(virtual_mac=p.UNIT, adopted=True, stale=False, last_http=200,
                 last_attempt=100, snapshot=dict(observed=95), bridge_run="123",
                 profile_seq=2, plan=None, virtual=profile)
        start = p.profile(s, 106)
        self.assertFalse(p.transition(start, start))
        off = p.profile(dict(s, profile_seq=3, virtual=dict(profile, disable=[3])), 110)
        self.assertTrue(p.transition(start, off))
        self.assertTrue(p.transition(off, ("123", 4, False)))
        for change in [dict(virtual_mac="test"), dict(last_http=400), dict(stale=True),
                       dict(adopted=False), dict(last_attempt=10), dict(snapshot=dict(observed=5)),
                       dict(virtual=dict(profile, disable=[8])), dict(virtual=dict(profile, disable=[1, 3])),
                       dict(virtual=dict(profile, protected=True)), dict(plan=dict(profile, invalid=True))]:
            with self.subTest(change=change), self.assertRaises(RuntimeError):
                p.profile(dict(s, **change), 110)
        for event in [("456", 3, True), ("123", 2, True), ("123", 4, True), ("123", 3, False)]:
            with self.assertRaises(RuntimeError):
                p.transition(start, event)

    def setUp(self):
        output = patch.object(p, "note")
        output.start()
        self.addCleanup(output.stop)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        for obj, key, value in [(p,"PENDING",root/"pending"), (p,"LOG",root/"log"),
                                (p.c,"STOP",root/"stop"), (p.c,"WORK",root)]:
            patcher = patch.object(obj, key, value)
            patcher.start()
            self.addCleanup(patcher.stop)
        (root / "mac").write_text("02:00:00:00:00:01")
        self.sw = p.Switch("t100")
        self.sw.sample = Mock()
        self.base = [[f"Port {i}", "Enabled", "Auto", "1000MF" if i == 8 else "Link Down", "Off", "Off"]
                     for i in range(1,9)]
        self.state = copy.deepcopy(self.base)
        self.ops = []
        self.start, self.off, self.on = ("123", 1, False), ("123", 2, True), ("123", 3, False)

        def settings(op):
            self.ops.append(op)
            if op in ("disable","restore"):
                self.assertTrue(p.PENDING.exists())
                self.state[2][1] = "Disabled" if op == "disable" else "Enabled"
            return copy.deepcopy(self.state)
        self.sw.settings = settings

    def check_cycle(self, error=None):
        self.sw.wait_event = Mock(side_effect=[self.off, error or self.on])
        with patch.object(p,"read_event",side_effect=[self.start,self.off,self.off]):
            if error:
                with self.assertRaises(type(error)):
                    self.sw.cycle(False)
            else:
                self.sw.cycle(False)
        self.assertEqual(self.ops,["preview","disable","inspect","restore","inspect"])
        self.assertEqual(self.base, self.state)
        self.assertFalse(p.PENDING.exists())

    def test_round_trip(self):
        self.check_cycle()

    def test_timeout_restores(self):
        self.check_cycle(RuntimeError("timeout"))

    def test_interruption_restores(self):
        self.check_cycle(KeyboardInterrupt())

    def test_reject_old_request(self):
        with patch.object(p,"read_event",return_value=self.off), self.assertRaises(RuntimeError):
            self.sw.cycle(False)
        self.assertEqual(self.ops,["preview"])

    def test_cancelled(self):
        self.sw.wait_event = Mock(return_value=self.off)
        with patch.object(p,"read_event",side_effect=[self.start,self.on]), self.assertRaises(RuntimeError):
            self.sw.cycle(False)
        self.assertEqual(self.ops,["preview"])

    def test_verify_failure_restores(self):
        self.sw.wait_event = Mock(return_value=self.off)
        self.sw.sample.side_effect = [None,None,RuntimeError("wrong state"),None]
        with patch.object(p,"read_event",side_effect=[self.start,self.off,self.off]), self.assertRaises(RuntimeError):
            self.sw.cycle(False)
        self.assertEqual(self.base,self.state)
        self.assertFalse(p.PENDING.exists())

    def test_failed_restore_blocks_next_cycle(self):
        p.PENDING.touch()
        self.sw.settings = Mock(side_effect=RuntimeError("no session"))
        with patch.object(p.time,"sleep"), self.assertRaises(RuntimeError):
            self.sw.restore(self.base)
        self.assertTrue(p.PENDING.exists())
        with self.assertRaises(RuntimeError):
            self.sw.cycle(False)
        self.assertEqual(self.sw.settings.call_count,2)
