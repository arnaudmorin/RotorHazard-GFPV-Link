import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

import fakes  # noqa: E402,F401  (installs RH stubs)
from gfpvlink.client import Delta, SyncClient  # noqa: E402


class FakeHttp:
    def __init__(self, responses=None):
        self.calls = []
        self.responses = list(responses or [])

    def request(self, method, url, json, headers, timeout):
        self.calls.append((method, url, json, headers))
        r = self.responses.pop(0) if self.responses else (200, {"ok": True, "revision": len(self.calls)})
        if isinstance(r, Exception):
            raise r
        return r


def make(responses=None):
    http = FakeHttp(responses)
    statuses = []
    client = SyncClient(http, lambda: {"classes": [], "pilots": [], "heats": [], "races": [], "live": {"state": "idle"}},
                        "2.0.0", on_status=lambda lvl, msg: statuses.append((lvl, msg)),
                        sleep=lambda s: None, start_thread=False)
    client.configure("https://srv/", "ev-1", "tok")
    return client, http, statuses


class DeltaTest(unittest.TestCase):
    def test_upsert_then_delete_cancels(self):
        d = Delta()
        d.add(heats=[{"id": 1}])
        d.add(deleted={"heats": [1]})
        self.assertEqual(d.to_payload(), {"deleted": {"heats": [1]}})
        d.add(heats=[{"id": 1, "v": 2}])
        self.assertEqual(d.to_payload(), {"heats": [{"id": 1, "v": 2}]})

    def test_newer_wins_on_merge(self):
        old, new = Delta(), Delta()
        old.add(heats=[{"id": 1, "v": "old"}, {"id": 2}], live={"state": "racing"})
        new.add(heats=[{"id": 1, "v": "new"}], deleted={"heats": [2]})
        new.merge(old)
        p = new.to_payload()
        self.assertEqual(p["heats"], [{"id": 1, "v": "new"}])
        self.assertEqual(p["deleted"], {"heats": [2]})
        self.assertEqual(p["live"], {"state": "racing"})


class ClientTest(unittest.TestCase):
    def test_snapshot_first_then_merged_delta(self):
        c, http, _ = make()
        c.enqueue(heats=[{"id": 1}])  # dropped: snapshot pending covers it... until it is sent
        self.assertTrue(c.step())
        method, url, body, headers = http.calls[0]
        self.assertEqual((method, url), ("PUT", "https://srv/api/v2/events/ev-1/snapshot"))
        self.assertEqual(headers["Authorization"], "Bearer tok")
        self.assertEqual(body["protocol"], 2)
        self.assertFalse(c.step(), "nothing left: the snapshot covered the earlier delta")

        c.enqueue(heats=[{"id": 1, "v": 1}])
        c.enqueue(heats=[{"id": 1, "v": 2}], live={"state": "racing"})
        c.step()
        method, url, body, _ = http.calls[1]
        self.assertEqual(method, "POST")
        self.assertEqual(body["heats"], [{"id": 1, "v": 2}])
        self.assertEqual(body["live"], {"state": "racing"})

    def test_network_error_keeps_work(self):
        c, http, statuses = make([(200, {}), OSError("down"), (200, {})])
        c.step()  # snapshot
        c.enqueue(races=[{"id": 5}])
        self.assertTrue(c.step())  # fails, retried later
        c.enqueue(races=[{"id": 6}])
        c.step()
        self.assertEqual(sorted(r["id"] for r in http.calls[2][2]["races"]), [5, 6])

    def test_422_on_delta_triggers_snapshot(self):
        c, http, _ = make([(200, {}), (422, {"message": "bad"}), (200, {})])
        c.step()
        c.enqueue(heats=[{"id": 1}])
        c.step()
        c.step()
        self.assertEqual(http.calls[2][0], "PUT")

    def test_401_blocks_until_reconfigured(self):
        c, http, statuses = make([(401, {})])
        c.step()
        c.enqueue(heats=[{"id": 1}])
        self.assertFalse(c.step())
        self.assertEqual(len(http.calls), 1)
        self.assertIn("token", statuses[-1][1])
        c.configure("https://srv", "ev-1", "new-token")
        c.step()
        self.assertEqual(http.calls[-1][3]["Authorization"], "Bearer new-token")

    def test_health_protocol_mismatch(self):
        c, http, _ = make([(200, {"protocol": 3})])
        ok, msg = c.health()
        self.assertFalse(ok)
        self.assertIn("update the plugin", msg)

    def test_unconfigured_ignores_enqueue(self):
        c, http, _ = make()
        c.configure(None, None, None)
        c.enqueue(heats=[{"id": 1}])
        self.assertFalse(c.step())
        self.assertEqual(http.calls, [])


if __name__ == "__main__":
    unittest.main()
