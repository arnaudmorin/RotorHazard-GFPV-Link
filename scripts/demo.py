#!/usr/bin/env python3
"""Live demo: plays the rest of a race day against a GFPV Link server, like a timer would.

Loads server/tests/fixtures/snapshot_raceday.json (qualifier + FAI 16 double elimination,
Race 7 running), then runs every remaining bracket race: fills the heat's pilots from the
seeds (as RotorHazard does when a heat becomes current), staging -> racing -> done, random
lap times, results, next heat. Loops forever (restarting the bracket) until Ctrl+C.

With --qualifier it plays a qualification instead: 24 pilots in 6 heats, 4 rounds, a heat
after another, with the "Best 3 consecutive laps" ranking updated after every race.

    python3 scripts/demo.py http://127.0.0.1:8098 <event-id> <push-token> [--qualifier] [--fast]

Stdlib only. Times: staging 5 s, racing 25 s, done 4 s, idle 6 s (--fast divides by 3).
"""
import copy
import json
import pathlib
import random
import sys
import time
import urllib.request

FIXTURE = pathlib.Path(__file__).resolve().parent.parent / "server/tests/fixtures/snapshot_raceday.json"


def push(base, slug, token, method, path, body):
    req = urllib.request.Request(
        f"{base}/api/v2/events/{slug}/{path}",
        data=json.dumps(body).encode(),
        method=method,
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=10) as res:
        return json.load(res)["revision"]


def now_ms():
    return int(time.time() * 1000)


CALLSIGNS = ["Vortex", "Kestrel", "Blaze", "Orbit", "Nova", "Riptide", "Falco", "Zenith", "Drift", "Pixel",
             "Havoc", "Spark", "Turbo", "Manta", "Echo", "Glitch", "Raptor", "Comet", "Fuse", "Ion",
             "Jinx", "Lynx", "Moxie", "Nitro"]
FREQS = [("R1", 5658), ("R3", 5732), ("R6", 5843), ("R8", 5917)]


def fmt(ms):
    return f"{ms // 60000}:{(ms % 60000) / 1000:06.3f}"


def best_consecutive(laps, n=3):
    return min((sum(laps[i:i + n]) for i in range(len(laps) - n + 1)), default=None)


def qualifier(base, slug, token, wait):
    """Qualification: rounds of every heat, ranking by best 3 consecutive laps."""
    rounds = 4
    pilots = [{"id": i + 1, "callsign": c, "name": None, "color": None} for i, c in enumerate(CALLSIGNS)]
    skill = {p["id"]: 18600 + random.randint(0, 2600) for p in pilots}
    heats = [{
        "id": 100 + h + 1, "class_id": 1, "name": f"Heat {h + 1}", "order": h + 1, "status": "confirmed",
        "slots": [{"node": n, "pilot_id": h * 4 + n + 1, "freq": {"label": FREQS[n][0], "mhz": FREQS[n][1]}, "seed": None}
                  for n in range(4)],
    } for h in range(len(pilots) // 4)]
    cls = {"id": 1, "name": "Qualification", "kind": "qualifier", "format": None, "order": 1,
           "ranking_label": "Best 3 consecutive laps", "ranking": []}
    live = lambda heat_id, state: {"current_heat_id": heat_id, "state": state, "updated_at": now_ms()}
    rev = push(base, slug, token, "PUT", "snapshot", {"protocol": 2, "plugin_version": "2.0.0-demo", "classes": [cls],
               "pilots": pilots, "heats": heats, "races": [], "live": live(heats[0]["id"], "idle")})
    print(f"qualifier snapshot loaded (revision {rev})")
    delta = lambda **kw: push(base, slug, token, "POST", "delta", {"protocol": 2, "plugin_version": "2.0.0-demo", **kw})

    best = {}  # pilot -> best 3 consecutive
    race_id = 1
    for rnd in range(1, rounds + 1):
        for i, heat in enumerate(heats):
            delta(live=live(heat["id"], "staging"))
            print(f"Round {rnd} {heat['name']}: staging")
            wait(5)
            started = now_ms()
            delta(live=live(heat["id"], "racing"))
            print(f"Round {rnd} {heat['name']}: racing")
            wait(25)
            delta(live=live(heat["id"], "done"))
            wait(4)
            rows = []
            for slot in heat["slots"]:
                pid = slot["pilot_id"]
                laps = [skill[pid] + random.randint(-500, 1200) for _ in range(random.choice([4, 5, 5, 6]))]
                rows.append({"pilot_id": pid, "laps": laps, "total_ms": sum(laps), "best_lap_ms": min(laps)})
                b = best_consecutive(laps)
                if b is not None and (pid not in best or b < best[pid]):
                    best[pid] = b
            rows.sort(key=lambda r: (-len(r["laps"]), r["total_ms"]))
            for pos, r in enumerate(rows, 1):
                r["position"] = pos
            ranked = sorted(best.items(), key=lambda kv: kv[1])
            cls["ranking"] = [{"pilot_id": pid, "position": pos, "metric": fmt(v)} for pos, (pid, v) in enumerate(ranked, 1)]
            nxt = heats[(i + 1) % len(heats)]
            last = rnd == rounds and i == len(heats) - 1
            delta(races=[{"id": race_id, "heat_id": heat["id"], "class_id": 1, "round": rnd, "started_at": started, "results": rows}],
                  classes=[cls], live=live(heat["id"] if last else nxt["id"], "idle"))
            race_id += 1
            print(f"Round {rnd} {heat['name']}: results saved, leader {CALLSIGNS[ranked[0][0] - 1]} {fmt(ranked[0][1])}")
            wait(6)
    print("Qualification finished. Restarting in 30 s…")
    wait(30)


def main():
    if len(sys.argv) < 4:
        sys.exit(__doc__)
    base, slug, token = sys.argv[1].rstrip("/"), sys.argv[2], sys.argv[3]
    speed = 3 if "--fast" in sys.argv else 1
    wait = lambda s: time.sleep(s / speed)
    if "--qualifier" in sys.argv:
        while True:
            qualifier(base, slug, token, wait)
    fixture = json.loads(FIXTURE.read_text())

    while True:
        snap = copy.deepcopy(fixture)
        heats = {h["id"]: h for h in snap["heats"]}
        bracket = sorted((h for h in snap["heats"] if h["class_id"] == 2), key=lambda h: h["order"])
        results = {r["heat_id"]: r for r in snap["races"]}  # heat id -> race
        next_race_id = max(r["id"] for r in snap["races"]) + 1

        rev = push(base, slug, token, "PUT", "snapshot", snap)
        print(f"snapshot loaded (revision {rev})")
        delta = lambda **kw: push(base, slug, token, "POST", "delta", {"protocol": 2, "plugin_version": "2.0.0-demo", **kw})
        live = lambda heat_id, state: {"current_heat_id": heat_id, "state": state, "updated_at": now_ms()}

        for heat in [h for h in bracket if h["id"] not in results]:
            # Resolve seeded slots from finished races, as RH does at set_heat.
            for slot in heat["slots"]:
                seed = slot.get("seed")
                if slot["pilot_id"] is None and seed and seed["type"] == "heat" and seed["id"] in results:
                    slot["pilot_id"] = next(r["pilot_id"] for r in results[seed["id"]]["results"] if r["position"] == seed["rank"])
            heat["status"] = "confirmed"
            if heat["id"] != snap["live"]["current_heat_id"]:
                delta(heats=[heat], live=live(heat["id"], "idle"))
                print(f"{heat['name']}: current heat")
                wait(6)
            delta(live=live(heat["id"], "staging"))
            print(f"{heat['name']}: staging")
            wait(5)
            started = now_ms()
            delta(live=live(heat["id"], "racing"))
            print(f"{heat['name']}: racing")
            wait(25)
            delta(live=live(heat["id"], "done"))
            wait(4)

            rows = []
            for slot in heat["slots"]:
                if slot["pilot_id"] is None:
                    continue
                skill = 19000 + (slot["pilot_id"] * 97) % 1500
                laps = [skill + random.randint(-400, 900) for _ in range(3)]
                rows.append({"pilot_id": slot["pilot_id"], "laps": laps, "total_ms": sum(laps), "best_lap_ms": min(laps)})
            rows.sort(key=lambda r: r["total_ms"])
            for pos, r in enumerate(rows, 1):
                r["position"] = pos
            race = {"id": next_race_id, "heat_id": heat["id"], "class_id": 2, "round": 1, "started_at": started, "results": rows}
            next_race_id += 1
            results[heat["id"]] = race
            later = [h for h in bracket if h["id"] not in results]
            delta(races=[race], live=live(later[0]["id"] if later else heat["id"], "idle"))
            print(f"{heat['name']}: results " + ", ".join(str(r["pilot_id"]) for r in rows))

        print("Bracket finished. Restarting in 30 s…")
        wait(30)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        pass
