"""Ad-hoc mirror of the server payload rules (server/internal/api/payload.go), for recorded payloads."""
import json, re, sys
errs = []
def e(p, m): errs.append(f"{p}: {m}")
def isint(v): return isinstance(v, int) and not isinstance(v, bool)
def s(v, p, opt=False, mx=120):
    if v is None and opt: return
    if not isinstance(v, str) or not v.strip(): return e(p, "string")
    if len(v) > mx: e(p, "too long")
def i(v, p, opt=False):
    if v is None and opt: return
    if not isint(v): e(p, f"int, got {v!r}")
def uniq(items, key, p):
    seen = [x[key] for x in items]
    if len(seen) != len(set(seen)): e(p, f"dup {key}")
def check(b, snapshot):
    if b.get("protocol") != 2: e("protocol", "!=2")
    for k in ("classes", "pilots", "heats", "races", "live"):
        if snapshot and k not in b: e(k, "missing")
    for n, c in enumerate(b.get("classes", [])):
        p = f"classes[{n}]"; i(c["id"], p); s(c["name"], p); 
        if c["kind"] not in ("qualifier", "bracket", "other"): e(p, "kind")
        s(c.get("format"), p+".format", True, 32); i(c.get("order"), p+".order", True); s(c.get("ranking_label"), p+".rl", True)
        for m, r in enumerate(c.get("ranking") or []):
            i(r["pilot_id"], f"{p}.ranking[{m}]"); i(r["position"], f"{p}.ranking[{m}].pos"); s(r.get("metric"), f"{p}.ranking[{m}].metric", True)
        uniq(c.get("ranking") or [], "pilot_id", p)
    for n, x in enumerate(b.get("pilots", [])):
        p = f"pilots[{n}]"; i(x["id"], p); s(x["callsign"], p); s(x.get("name"), p, True)
        if x.get("color") is not None and not re.fullmatch(r"#[0-9a-fA-F]{3,8}", x["color"]): e(p, "color")
    for n, h in enumerate(b.get("heats", [])):
        p = f"heats[{n}]"; i(h["id"], p); i(h.get("class_id"), p+".class_id", True); s(h["name"], p); i(h.get("order"), p, True)
        if h.get("status", "planned") not in ("planned", "projected", "confirmed"): e(p, "status")
        if len(h["slots"]) > 16: e(p, "slots")
        for m, sl in enumerate(h["slots"]):
            q = f"{p}.slots[{m}]"; i(sl["node"], q); i(sl.get("pilot_id"), q, True)
            if sl.get("freq"): s(sl["freq"].get("label"), q+".freq", True, 8); i(sl["freq"].get("mhz"), q+".mhz", True)
            if sl.get("seed"):
                if sl["seed"]["type"] not in ("heat", "class"): e(q, "seed type")
                i(sl["seed"]["id"], q); i(sl["seed"]["rank"], q)
        uniq(h["slots"], "node", p)
    for n, r in enumerate(b.get("races", [])):
        p = f"races[{n}]"; i(r["id"], p); i(r["heat_id"], p); i(r.get("class_id"), p, True); i(r.get("round"), p, True); i(r.get("started_at"), p+".started_at", True)
        for m, x in enumerate(r["results"]):
            q = f"{p}.results[{m}]"; i(x["pilot_id"], q); i(x.get("position"), q+".pos", True); i(x.get("total_ms"), q+".total", True); i(x.get("best_lap_ms"), q+".best", True)
            for k, l in enumerate(x["laps"]): i(l, f"{q}.laps[{k}]")
        uniq(r["results"], "pilot_id", p)
    for k in ("classes", "pilots", "heats", "races"):
        if k in b: uniq(b[k], "id", k)
    if b.get("live") is not None:
        lv = b["live"]; i(lv.get("current_heat_id"), "live.current_heat_id", True); i(lv.get("updated_at"), "live.updated_at", True)
        if lv.get("state", "idle") not in ("idle", "staging", "racing", "done"): e("live", "state")
for f in sys.argv[1:]:
    d = json.load(open(f)); body = d.get("body", d)
    errs.clear(); check(body, f.endswith("snapshot.json") or "snapshot_" in f)
    print(("OK  " if not errs else "BAD ") + f.split("/")[-1], *errs[:5])
