#!/usr/bin/env python3
"""Generate protocol-v2 fixtures for a realistic race day.

Class 1 = qualifier (16 pilots, 4 heats x 3 rounds, all raced).
Class 2 = FAI 16 double elimination, seeded exactly like RotorHazard 4.5.2's
          rh_heatgenerator_standard.bracket_2e_16_fai. Races 1-6 are done and
          race 7 is running.

Outputs (next to this script):
  snapshot_raceday.json   full snapshot (PUT .../snapshot)
  delta_race7_done.json   delta: race 7 finishes, current heat -> race 8

The web app reuses these fixtures (phase 3) as mock API data.
Run: python3 generate.py
"""
import copy
import json
import random
from pathlib import Path

HERE = Path(__file__).parent
random.seed(42)

CALLSIGNS = ["Vortex", "Kestrel", "Blaze", "Orbit", "Nova", "Riptide", "Falco", "Zenith",
             "Drift", "Pixel", "Havoc", "Spark", "Turbo", "Manta", "Echo", "Glitch"]
FREQS = [{"label": "R1", "mhz": 5658}, {"label": "R3", "mhz": 5732},
         {"label": "R6", "mhz": 5843}, {"label": "R8", "mhz": 5917}]
T0 = 1764240000000  # 2025-11-27 10:40 UTC

# Seed rank -> pilot id. Pilot ids 1..16; seed n = CALLSIGNS[n-1].
pilots = [{"id": i + 1, "callsign": c, "name": None, "color": None} for i, c in enumerate(CALLSIGNS)]


def lap_times(skill, n):
    return [int(random.gauss(19000 + skill * 120, 350)) for _ in range(n)]


# ---------------------------------------------------------------- qualifier
qual_heats, races = [], []
race_id = 0
best3 = {}
for h in range(4):
    heat_id = 100 + h + 1
    members = [h * 4 + k + 1 for k in range(4)]  # pilot ids
    qual_heats.append({
        "id": heat_id, "class_id": 1, "name": f"Heat {h + 1}", "order": h + 1, "status": "confirmed",
        "slots": [{"node": n, "pilot_id": pid, "freq": FREQS[n], "seed": None} for n, pid in enumerate(members)],
    })
    for rnd in range(1, 4):
        race_id += 1
        results = []
        for pid in members:
            laps = lap_times(pid, 4)
            results.append({"pilot_id": pid, "laps": laps, "total_ms": sum(laps), "best_lap_ms": min(laps)})
            best = min(sum(laps[i:i + 3]) for i in range(len(laps) - 2))
            best3[pid] = min(best3.get(pid, 10 ** 9), best)
        results.sort(key=lambda r: r["total_ms"])
        for pos, r in enumerate(results, 1):
            r["position"] = pos
        races.append({"id": race_id, "heat_id": heat_id, "class_id": 1, "round": rnd,
                      "started_at": T0 + race_id * 240000, "results": results})


def fmt(ms):
    return f"{ms // 60000}:{(ms % 60000) / 1000:06.3f}"


ranking = sorted(best3.items(), key=lambda kv: kv[1])
qual_rank_to_pilot = {i + 1: pid for i, (pid, _) in enumerate(ranking)}

# ------------------------------------------------------------------ bracket
# (seed_rank, seed_index) pairs, copied from rh_heatgenerator_standard bracket_2e_16_fai.
# 'Q' = seeded from qualifier class ranking.
FAI16DE = [
    ("Race 1", [("Q", 1), ("Q", 8), ("Q", 9), ("Q", 16)]),
    ("Race 2", [("Q", 4), ("Q", 5), ("Q", 12), ("Q", 13)]),
    ("Race 3", [("Q", 3), ("Q", 6), ("Q", 10), ("Q", 14)]),
    ("Race 4", [("Q", 2), ("Q", 7), ("Q", 11), ("Q", 15)]),
    ("Race 5", [(4, 0), (3, 1), (3, 2), (4, 3)]),
    ("Race 6", [(4, 1), (3, 0), (3, 3), (4, 2)]),
    ("Race 7", [(2, 0), (1, 0), (1, 1), (2, 1)]),
    ("Race 8", [(2, 2), (1, 2), (1, 3), (2, 3)]),
    ("Race 9", [(4, 7), (2, 5), (1, 4), (3, 6)]),
    ("Race 10", [(4, 6), (2, 4), (1, 5), (3, 7)]),
    ("Race 11", [(2, 8), (1, 8), (1, 9), (2, 9)]),
    ("Race 12", [(2, 6), (1, 6), (1, 7), (2, 7)]),
    ("Race 13", [(4, 11), (2, 10), (1, 10), (3, 11)]),
    ("Final", [(2, 12), (2, 11), (1, 11), (1, 12)]),
]
DONE = 6  # races 1..6 have results
HEAT_BASE = 200

finish = {}  # heat index -> [pilot ids by position]
bracket_heats = []
for idx, (name, seeds) in enumerate(FAI16DE):
    heat_id = HEAT_BASE + idx + 1
    slots = []
    for node, seed in enumerate(seeds):
        if seed[0] == "Q":
            rank = seed[1]
            slot_seed = {"type": "class", "id": 1, "rank": rank}
            pid = qual_rank_to_pilot[rank]
        else:
            rank, src = seed
            slot_seed = {"type": "heat", "id": HEAT_BASE + src + 1, "rank": rank}
            pid = finish[src][rank - 1] if src in finish else None
        slots.append({"node": node, "pilot_id": pid, "freq": FREQS[node], "seed": slot_seed})
    status = "confirmed" if all(s["pilot_id"] for s in slots) else "planned"
    bracket_heats.append({"id": heat_id, "class_id": 2, "name": name, "order": idx + 1,
                          "status": status, "slots": slots})
    if idx < DONE:
        race_id += 1
        results = []
        for s in slots:
            laps = lap_times(s["pilot_id"], 3)
            results.append({"pilot_id": s["pilot_id"], "laps": laps, "total_ms": sum(laps), "best_lap_ms": min(laps)})
        results.sort(key=lambda r: r["total_ms"])
        for pos, r in enumerate(results, 1):
            r["position"] = pos
        finish[idx] = [r["pilot_id"] for r in results]
        races.append({"id": race_id, "heat_id": heat_id, "class_id": 2, "round": 1,
                      "started_at": T0 + race_id * 240000, "results": results})

classes = [
    {"id": 1, "name": "Qualification", "kind": "qualifier", "format": None, "order": 1,
     "ranking_label": "Best 3 consecutive laps",
     "ranking": [{"pilot_id": pid, "position": i + 1, "metric": fmt(ms)} for i, (pid, ms) in enumerate(ranking)]},
    {"id": 2, "name": "Double elimination", "kind": "bracket", "format": "fai16de", "order": 2,
     "ranking_label": None, "ranking": []},
]

current = HEAT_BASE + 7
snapshot = {
    "protocol": 2, "plugin_version": "2.0.0",
    "classes": classes, "pilots": pilots, "heats": qual_heats + bracket_heats, "races": races,
    "live": {"current_heat_id": current, "state": "racing", "updated_at": T0 + 99 * 60000},
}

# Delta: race 7 finishes, its children get pilots, current heat moves to race 8.
# Work on a copy so the snapshot above stays untouched.
bracket_heats = copy.deepcopy(bracket_heats)
r7 = next(h for h in bracket_heats if h["id"] == current)
race_id += 1
res = []
for s in r7["slots"]:
    laps = lap_times(s["pilot_id"], 3)
    res.append({"pilot_id": s["pilot_id"], "laps": laps, "total_ms": sum(laps), "best_lap_ms": min(laps)})
res.sort(key=lambda r: r["total_ms"])
for pos, r in enumerate(res, 1):
    r["position"] = pos
finish[6] = [r["pilot_id"] for r in res]
changed = []
for h in bracket_heats:
    touched = False
    for s in h["slots"]:
        sd = s["seed"]
        if sd["type"] == "heat" and sd["id"] == current:
            s["pilot_id"] = finish[6][sd["rank"] - 1]
            touched = True
    if touched:
        changed.append(h)
delta = {
    "protocol": 2, "plugin_version": "2.0.0",
    "races": [{"id": race_id, "heat_id": current, "class_id": 2, "round": 1,
               "started_at": T0 + race_id * 240000, "results": res}],
    "heats": changed,
    "live": {"current_heat_id": current + 1, "state": "idle", "updated_at": T0 + 103 * 60000},
}

for name, data in [("snapshot_raceday.json", snapshot), ("delta_race7_done.json", delta)]:
    (HERE / name).write_text(json.dumps(data, indent=1) + "\n")
    print("wrote", name)
