"""A tiny in-memory stand-in for rhapi, enough for PayloadBuilder."""
import json
import sys
import types
from types import SimpleNamespace as NS

# Stub RotorHazard modules so `gfpvlink` imports outside RH.
for name in ("eventmanager", "RHUI", "requests"):
    if name not in sys.modules:
        sys.modules[name] = types.ModuleType(name)
sys.modules["eventmanager"].Evt = NS()
for attr in ("UIField", "UIFieldSelectOption", "UIFieldType"):
    setattr(sys.modules["RHUI"], attr, NS)
if not hasattr(sys.modules["requests"], "Session"):
    sys.modules["requests"].Session = object


class FakeDB:
    def __init__(self):
        self.raceclasses = []
        self.pilots = []
        self._heats = []
        self._slots = {}          # heat_id -> [slot]
        self._races = []
        self._runs = {}           # race_id -> [run]
        self._laps = {}           # run_id -> [lap]
        self._results = {}        # race_id -> leaderboard dict
        self._formats = {}
        self._attrs = {}          # (class_id, name) -> value
        self._ranking = {}        # class_id -> ranking dict
        self._class_results = {}  # class_id -> leaderboard dict
        self.altered = []

    # helpers to build data
    def add_class(self, cid, name, order=None):
        c = NS(id=cid, name=name, order=order)
        self.raceclasses.append(c)
        return c

    def add_heat(self, hid, class_id, name, status=2, order=None, slots=()):
        self._heats.append(NS(id=hid, class_id=class_id, name=name, auto_name=None, status=status, order=order))
        self._slots[hid] = [NS(id=hid * 100 + i, **s) for i, s in enumerate(slots)]

    def add_race(self, rid, heat_id, class_id, round_id=1, format_id=None, runs=(), board=None):
        self._races.append(NS(id=rid, heat_id=heat_id, class_id=class_id, round_id=round_id, format_id=format_id,
                              start_time_formatted="2026-11-27 10:00:00.000"))
        self._runs[rid] = []
        for i, (pilot_id, laps) in enumerate(runs):
            run = NS(id=rid * 100 + i, pilot_id=pilot_id)
            self._runs[rid].append(run)
            self._laps[run.id] = [NS(lap_time=t, lap_time_stamp=n, deleted=deleted) for n, (t, deleted) in enumerate(laps)]
        if board is not None:
            self._results[rid] = {"meta": {"primary_leaderboard": "by_race_time"}, "by_race_time": board}

    # rhapi.db API
    def raceclass_attribute_value(self, race_class, name, default_value=None):
        cid = race_class.id if hasattr(race_class, "id") else race_class
        return self._attrs.get((cid, name), default_value)

    def raceclass_by_id(self, cid):
        return next((c for c in self.raceclasses if c.id == cid), None)

    def raceclass_alter(self, cid, attributes=None, **kw):
        self.altered.append((cid, attributes))
        for k, v in (attributes or {}).items():
            self._attrs[(cid, k)] = v

    def raceclass_ranking(self, race_class):
        return self._ranking.get(race_class.id)

    def raceclass_results(self, race_class):
        return self._class_results.get(race_class.id)

    def heats_by_class(self, cid):
        return [h for h in self._heats if h.class_id == cid]

    def heat_by_id(self, hid):
        return next((h for h in self._heats if h.id == hid), None)

    def slots_by_heat(self, hid):
        return list(self._slots.get(hid, []))

    def races_by_raceclass(self, cid):
        return [r for r in self._races if r.class_id == cid]

    def races_by_heat(self, hid):
        return [r for r in self._races if r.heat_id == hid]

    def race_by_id(self, rid):
        return next((r for r in self._races if r.id == rid), None)

    def pilotruns_by_race(self, rid):
        return self._runs.get(rid, [])

    def laps_by_pilotrun(self, run_id):
        return self._laps.get(run_id, [])

    def race_results(self, race):
        return self._results.get(race.id)

    def raceformat_by_id(self, fid):
        return self._formats.get(fid)

    def pilot_by_id(self, pid):
        return next((p for p in self.pilots if p.id == pid), None)

    def option(self, name, default=None):
        return default


def make_rhapi(db=None, current_heat=None, status=0):
    frequencies = json.dumps({"b": ["R", "R", "R", "R"], "c": [1, 3, 6, 8], "f": [5658, 5732, 5843, 5917]})
    return NS(
        db=db or FakeDB(),
        race=NS(heat=current_heat, status=status, frequencyset=NS(frequencies=frequencies)),
    )


def slot(node, pilot_id=None, method=0, seed_id=None, seed_rank=None):
    return dict(node_index=node, pilot_id=pilot_id, method=method, seed_id=seed_id, seed_rank=seed_rank)
