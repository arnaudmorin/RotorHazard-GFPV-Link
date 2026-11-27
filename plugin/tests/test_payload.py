import os
import sys
import unittest
from types import SimpleNamespace as NS

sys.path.insert(0, os.path.dirname(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from fakes import FakeDB, make_rhapi, slot  # noqa: E402  (installs RH stubs first)
from gfpvlink.payload import ATTR_FORMAT, ATTR_KIND, PayloadBuilder, bracket_format  # noqa: E402


def bracket_db():
    """Qualifier class 1 (one heat, raced) + bracket class 2 (race 1 seeded from class, race 2 from heats)."""
    db = FakeDB()
    db.pilots = [NS(id=i, callsign=f"P{i}", name=f"Real {i}", color="#ff0000" if i == 1 else "none") for i in range(1, 5)]
    db.add_class(1, "Qualif", order=1)
    db.add_class(2, "Elim", order=2)
    db.add_heat(10, 1, "Heat 1", slots=[slot(n, pilot_id=n + 1) for n in range(4)])
    db.add_heat(20, 2, "Race 1", slots=[slot(n, pilot_id=n + 1, method=2, seed_id=1, seed_rank=n + 1) for n in range(4)])
    db.add_heat(21, 2, "Race 2", status=0, slots=[
        slot(0, method=1, seed_id=20, seed_rank=1),
        slot(1, method=1, seed_id=20, seed_rank=2),
        slot(None),  # empty, unseeded: skipped
    ])
    return db


class PayloadTest(unittest.TestCase):
    def test_bracket_format(self):
        self.assertEqual(bracket_format("Regulation_bracket__double_elimination", {"standard": "fai16"}), "fai16de")
        self.assertEqual(bracket_format("Regulation_bracket__single_elimination", {"standard": "fai32"}), "fai32se")
        self.assertEqual(bracket_format("Regulation_bracket__double_elimination", {"standard": "multigp16"}), "multigp16de")
        self.assertIsNone(bracket_format("Balanced_random_fill", {}))

    def test_class_kind_auto_and_override(self):
        db = bracket_db()
        b = PayloadBuilder(make_rhapi(db))
        self.assertEqual(b.class_kind(db.raceclasses[0]), "qualifier")
        self.assertEqual(b.class_kind(db.raceclasses[1]), "bracket")  # has HEAT_RESULT seeds
        db._attrs[(1, ATTR_KIND)] = "hidden"
        self.assertEqual(list(b.synced_classes()), [2])

    def test_class_format_only_for_brackets(self):
        db = bracket_db()
        db._attrs[(2, ATTR_FORMAT)] = "fai16de"
        db._attrs[(1, ATTR_FORMAT)] = "fai16de"
        b = PayloadBuilder(make_rhapi(db))
        objs = {c["id"]: c for c in (b.class_obj(c, k, with_ranking=False) for c, k in b.synced_classes().values())}
        self.assertEqual(objs[2]["format"], "fai16de")
        self.assertIsNone(objs[1]["format"])

    def test_heat_slots_seeds_and_freqs(self):
        db = bracket_db()
        b = PayloadBuilder(make_rhapi(db))
        heats = {h["id"]: h for h in b.heats([1, 2])}
        r1 = heats[20]
        self.assertEqual(r1["slots"][0]["seed"], {"type": "class", "id": 1, "rank": 1})
        self.assertEqual(r1["slots"][1]["freq"], {"label": "R3", "mhz": 5732})
        r2 = heats[21]
        self.assertEqual(r2["status"], "planned")
        self.assertEqual(len(r2["slots"]), 2, "empty unseeded slot skipped")
        self.assertEqual(r2["slots"][1], {"node": 1, "pilot_id": None, "freq": None,
                                          "seed": {"type": "heat", "id": 20, "rank": 2}})

    def test_race_laps_skip_holeshot_and_deleted(self):
        db = bracket_db()
        db._formats[1] = NS(start_behavior=0)  # HOLESHOT
        db._formats[2] = NS(start_behavior=1)  # FIRST_LAP
        laps = [(3000.4, False), (19000.6, False), (20000, True), (18500, False)]
        board = [{"pilot_id": 1, "position": 1, "total_time_raw": 40500.2, "fastest_lap_raw": 18500},
                 {"pilot_id": 2, "position": None, "total_time_raw": 0, "fastest_lap_raw": 0}]
        db.add_race(1, 20, 2, format_id=1, runs=[(1, laps), (2, [])], board=board)
        db.add_race(2, 20, 2, format_id=2, runs=[(1, laps)])
        b = PayloadBuilder(make_rhapi(db))
        races = {r["id"]: r for r in b.races_for_heat(20)}
        p1 = races[1]["results"][0]
        self.assertEqual(p1["laps"], [19001, 18500], "holeshot and deleted lap removed, ms rounded")
        self.assertEqual((p1["position"], p1["total_ms"], p1["best_lap_ms"]), (1, 40500, 18500))
        p2 = races[1]["results"][1]
        self.assertEqual((p2["position"], p2["total_ms"], p2["laps"]), (None, None, []))
        self.assertEqual(races[2]["results"][0]["laps"], [3000, 19001, 18500], "FIRST_LAP keeps every crossing")
        self.assertIsInstance(races[1]["started_at"], int)

    def test_ranking_from_method_then_fallback(self):
        db = bracket_db()
        db._ranking[1] = {
            "meta": {"method_label": "Best 3 Rounds", "rank_fields": [{"name": "laps"}, {"name": "total_time"}, {"name": "starts"}]},
            "ranking": [{"pilot_id": 2, "position": 1, "laps": 12, "total_time": "3:01.2", "starts": 3},
                        {"pilot_id": None, "position": 2}],
        }
        b = PayloadBuilder(make_rhapi(db))
        label, rows = b.ranking(db.raceclasses[0])
        self.assertEqual(label, "Best 3 Rounds")
        self.assertEqual(rows, [{"pilot_id": 2, "position": 1, "metric": "12 · 3:01.2"}])

        db._ranking.clear()
        db._class_results[1] = {"meta": {"primary_leaderboard": "by_consecutives", "consecutives_count": 3},
                                "by_consecutives": [{"pilot_id": 3, "position": 1, "consecutives": "0:58.214"}]}
        label, rows = b.ranking(db.raceclasses[0])
        self.assertEqual(label, "Best 3 consecutive laps")
        self.assertEqual(rows[0]["metric"], "0:58.214")

    def test_pilot_privacy_and_color(self):
        db = bracket_db()
        b = PayloadBuilder(make_rhapi(db))
        p = b.pilots()
        self.assertIsNone(p[0]["name"])
        self.assertEqual(p[0]["color"], "#ff0000")
        self.assertIsNone(p[1]["color"], "non-hex color dropped")
        b.publish_names = True
        self.assertEqual(b.pilots()[0]["name"], "Real 1")

    def test_snapshot_shape(self):
        db = bracket_db()
        b = PayloadBuilder(make_rhapi(db, current_heat=20, status=1))
        snap = b.snapshot()
        self.assertEqual(set(snap), {"classes", "pilots", "heats", "races", "live"})
        self.assertEqual(snap["live"]["current_heat_id"], 20)
        self.assertEqual(snap["live"]["state"], "racing")
        self.assertEqual(len(snap["heats"]), 3)


if __name__ == "__main__":
    unittest.main()
