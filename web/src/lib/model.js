// Turns the public event JSON (docs/protocol.md) into what the screens need:
// bracket side/round per heat, pilots resolved from seeds, outcomes, running order.
// Pure functions, no Svelte: see model.test.js.

/**
 * @typedef {{ pilotId: number|null, node: number, freq: {label:string,mhz:number}|null,
 *             seed: {type:string,id:number,rank:number}|null, tentative: boolean }} Entry
 * @typedef {'upper'|'lower'|'final'} Side
 * @typedef {'adv'|'down'|'out'|'podium'} Outcome
 */

export function buildModel(data) {
  const classes = [...(data.classes || [])].sort((a, b) => a.order - b.order || a.id - b.id);
  const classById = new Map(classes.map((c) => [c.id, c]));
  const pilotById = new Map((data.pilots || []).map((p) => [p.id, p]));
  const heats = [...(data.heats || [])].sort((a, b) => a.order - b.order || a.id - b.id);
  const heatById = new Map(heats.map((h) => [h.id, h]));

  const racesByHeat = new Map();
  for (const race of data.races || []) {
    if (!racesByHeat.has(race.heat_id)) racesByHeat.set(race.heat_id, []);
    racesByHeat.get(race.heat_id).push(race);
  }
  for (const list of racesByHeat.values()) list.sort((a, b) => a.round - b.round || a.id - b.id);

  const m = {
    revision: data.revision ?? 0,
    event: data.event || {},
    live: data.live || { current_heat_id: null, state: 'idle', updated_at: null },
    classes,
    classById,
    pilotById,
    heats,
    heatById,
    racesByHeat,
    /** heatId -> { side, round } for heats of bracket classes */
    bracket: new Map(),
    /** "heatId:rank" -> heat that takes that finisher */
    consumers: new Map(),
  };

  for (const h of heats) {
    for (const slot of h.slots || []) {
      if (slot.seed?.type === 'heat') m.consumers.set(`${slot.seed.id}:${slot.seed.rank}`, h);
    }
  }
  for (const c of classes) {
    if (c.kind === 'bracket') inferBracket(m, c.id);
  }
  return m;
}

/** Heats of a class in running order. */
export function classHeats(m, classId) {
  return m.heats.filter((h) => h.class_id === classId);
}

export function races(m, heatId) {
  return m.racesByHeat.get(heatId) || [];
}

export function lastRace(m, heatId) {
  const list = races(m, heatId);
  return list.length ? list[list.length - 1] : null;
}

export function isBracketHeat(m, heat) {
  return m.classById.get(heat.class_id)?.kind === 'bracket';
}

/** A bracket heat runs once; once it has results it is finished. */
export function isFinished(m, heat) {
  return isBracketHeat(m, heat) && races(m, heat.id).length > 0;
}

/** How many of a heat's slots advance: the top half (2 of 4 in FAI brackets). */
function advanceCount(heat) {
  return Math.max(1, Math.floor((heat.slots?.length || 4) / 2));
}

/**
 * Side and round from the seed graph. RH bracket heats name their sources
 * ("2nd of Race 5"): a heat fed only by upper winners is upper; one fed by upper
 * losers or by lower heats is lower; one fed by both upper winners and lower heats
 * is the final. The last heat with feeders and no consumers is the final too
 * (single elimination).
 */
function inferBracket(m, classId) {
  const list = classHeats(m, classId);
  for (const h of list) {
    let upperWin = 0;
    let upperLose = 0;
    let lower = 0;
    let upperRound = 0;
    let lowerRound = 0;
    for (const slot of h.slots || []) {
      const seed = slot.seed;
      if (seed?.type !== 'heat') continue;
      const src = m.heatById.get(seed.id);
      const info = m.bracket.get(seed.id);
      if (!src || !info || src.class_id !== classId) continue;
      if (info.side === 'upper') {
        if (seed.rank <= advanceCount(src)) upperWin++;
        else upperLose++;
        upperRound = Math.max(upperRound, info.round);
      } else if (info.side === 'lower') {
        lower++;
        lowerRound = Math.max(lowerRound, info.round);
      }
    }
    let side;
    let round;
    if (upperWin && lower) {
      side = 'final';
      round = null;
    } else if (upperLose || lower) {
      side = 'lower';
      round = lowerRound + 1;
    } else {
      side = 'upper';
      round = upperRound + 1;
    }
    m.bracket.set(h.id, { side, round });
  }
  // Single elimination: the last fed heat nobody consumes is the final.
  const last = list[list.length - 1];
  if (last && m.bracket.get(last.id)?.side === 'upper' && list.length > 1) {
    const fed = (last.slots || []).some((s) => s.seed?.type === 'heat');
    const consumed = [...m.consumers.keys()].some((k) => k.startsWith(`${last.id}:`));
    if (fed && !consumed) m.bracket.set(last.id, { side: 'final', round: null });
  }
}

/**
 * Who flies in a heat. RH fills bracket slots only when the heat becomes current,
 * so unassigned seeded slots are resolved from the source heat's results
 * (or the source class ranking). Resolved-from-seed entries are `tentative`.
 * @returns {Entry[]}
 */
export function entries(m, heat) {
  const out = [];
  for (const slot of heat.slots || []) {
    let pilotId = slot.pilot_id ?? null;
    let tentative = false;
    if (pilotId == null && slot.seed) pilotId = resolveSeed(m, slot.seed);
    if (pilotId != null && slot.pilot_id == null) tentative = true;
    if (pilotId == null && !slot.seed) continue;
    out.push({ pilotId, node: slot.node, freq: slot.freq ?? null, seed: slot.seed ?? null, tentative });
  }
  return out.sort((a, b) => a.node - b.node);
}

export function resolveSeed(m, seed) {
  if (seed.type === 'heat') {
    const race = lastRace(m, seed.id);
    return race?.results.find((r) => r.position === seed.rank)?.pilot_id ?? null;
  }
  if (seed.type === 'class') {
    return m.classById.get(seed.id)?.ranking?.find((r) => r.position === seed.rank)?.pilot_id ?? null;
  }
  return null;
}

/** What a finishing position in a bracket heat leads to. */
export function outcome(m, heat, position) {
  const info = m.bracket.get(heat.id);
  if (!info || position == null) return null;
  if (info.side === 'final') return 'podium';
  const next = m.consumers.get(`${heat.id}:${position}`);
  if (!next) return 'out';
  if (info.side === 'upper' && m.bracket.get(next.id)?.side === 'lower') return 'down';
  return 'adv';
}

/**
 * Running order: the current heat, then what comes after it.
 * - Bracket class: its heats without results, in order.
 * - Other classes: the next heats of the class, wrapping around for the next round,
 *   unless a later class already has heats (the qualifier is over once its bracket exists).
 * - Then unraced heats of the other classes.
 */
export function runningOrder(m) {
  const cur = m.heatById.get(m.live.current_heat_id) || null;
  const unraced = (h) => races(m, h.id).length === 0;
  const classOrder = (h) => m.classById.get(h.class_id)?.order ?? 1e9;
  if (!cur) {
    return { current: null, upcoming: m.heats.filter(unraced).sort((a, b) => classOrder(a) - classOrder(b) || a.order - b.order) };
  }
  const same = classHeats(m, cur.class_id);
  let after;
  if (isBracketHeat(m, cur)) {
    after = same.filter((h) => h.id !== cur.id && unraced(h));
  } else {
    const i = same.findIndex((h) => h.id === cur.id);
    const curOrder = m.classById.get(cur.class_id)?.order ?? 0;
    const laterClassHasHeats = m.heats.some((h) => (m.classById.get(h.class_id)?.order ?? -1) > curOrder);
    after = same.slice(i + 1);
    if (!laterClassHasHeats) after = after.concat(same.slice(0, i));
  }
  const others = m.heats
    .filter((h) => h.class_id !== cur.class_id && unraced(h))
    .sort((a, b) => classOrder(a) - classOrder(b) || a.order - b.order);
  return { current: cur, upcoming: [...after, ...others] };
}

/**
 * A pilot's next heat and how many heats run before it.
 * `ahead` = 0 means the pilot is in the current heat.
 */
export function nextHeatFor(m, pilotId) {
  const { current, upcoming } = runningOrder(m);
  const seq = [];
  if (current && !isFinished(m, current)) seq.push(current);
  seq.push(...upcoming);
  for (let i = 0; i < seq.length; i++) {
    const e = entries(m, seq[i]).find((x) => x.pilotId === pilotId);
    if (e) return { heat: seq[i], entry: e, ahead: i, before: seq.slice(0, i) };
  }
  return null;
}

/** Every result of a pilot, newest first, with its race and heat. */
export function pilotResults(m, pilotId) {
  const out = [];
  for (const [heatId, list] of m.racesByHeat) {
    const heat = m.heatById.get(heatId);
    for (const race of list) {
      const result = race.results.find((r) => r.pilot_id === pilotId);
      if (result) out.push({ race, heat, result });
    }
  }
  return out.sort((a, b) => (b.race.started_at ?? 0) - (a.race.started_at ?? 0) || b.race.id - a.race.id);
}

/** Where a pilot stands in a bracket: { side, status: 'in'|'out'|'podium', position } or null. */
export function bracketStatus(m, pilotId, classId) {
  const done = pilotResults(m, pilotId).filter((x) => x.heat?.class_id === classId);
  if (!done.length) {
    const next = nextHeatFor(m, pilotId);
    if (next && next.heat.class_id === classId) return { side: m.bracket.get(next.heat.id)?.side, status: 'in' };
    return null;
  }
  const { heat, result } = done[0];
  const o = outcome(m, heat, result.position);
  if (o === 'podium') return { side: 'final', status: 'podium', position: result.position };
  if (o === 'out') return { side: m.bracket.get(heat.id)?.side, status: 'out' };
  const next = m.consumers.get(`${heat.id}:${result.position}`);
  return { side: next ? m.bracket.get(next.id)?.side : null, status: 'in' };
}

/** Best lap of a pilot over the whole day. */
export function bestLap(m, pilotId) {
  let best = null;
  for (const { result } of pilotResults(m, pilotId)) {
    if (result.best_lap_ms != null && (best == null || result.best_lap_ms < best)) best = result.best_lap_ms;
  }
  return best;
}

/** First ranking (in class order) that lists the pilot. */
export function rankingFor(m, pilotId) {
  for (const c of m.classes) {
    const row = c.ranking?.find((r) => r.pilot_id === pilotId);
    if (row) return { cls: c, row };
  }
  return null;
}

/** Pilots that appear anywhere in the day (in a slot, result or ranking), by callsign. */
export function activePilots(m) {
  return [...m.pilotById.values()].sort((a, b) => a.callsign.localeCompare(b.callsign, undefined, { sensitivity: 'base' }));
}

/**
 * Status of a heat on the bracket: 'done' (has results), 'live' (current heat),
 * 'next' (first in the running order) or 'pending'.
 */
export function heatStatus(m, heat, order = runningOrder(m)) {
  if (isFinished(m, heat)) return 'done';
  if (order.current?.id === heat.id) return 'live';
  if (order.upcoming[0]?.id === heat.id) return 'next';
  return 'pending';
}

/** Where a heat's finishers go: [{ heat, ranks: [1, 2] }], in running order. */
export function feeds(m, heat) {
  const by = new Map();
  for (const [key, target] of m.consumers) {
    const [src, rank] = key.split(':').map(Number);
    if (src !== heat.id) continue;
    if (!by.has(target.id)) by.set(target.id, { heat: target, ranks: [] });
    by.get(target.id).ranks.push(rank);
  }
  return [...by.values()]
    .map((f) => ({ ...f, ranks: f.ranks.sort((a, b) => a - b) }))
    .sort((a, b) => a.heat.order - b.heat.order);
}

/** Heats feeding into a heat (from its slot seeds). */
export function feeders(m, heat) {
  const ids = new Set();
  for (const s of heat.slots || []) if (s.seed?.type === 'heat') ids.add(s.seed.id);
  return [...ids].map((id) => m.heatById.get(id)).filter(Boolean);
}

/**
 * A bracket class laid out for display:
 * { upper: [[heat…] per round], lower: [...], final: [heat…], done, total }
 */
export function bracketLayout(m, classId) {
  const out = { upper: [], lower: [], final: [], done: 0, total: 0 };
  for (const heat of classHeats(m, classId)) {
    const b = m.bracket.get(heat.id);
    if (!b) continue;
    out.total++;
    if (isFinished(m, heat)) out.done++;
    if (b.side === 'final') {
      out.final.push(heat);
      continue;
    }
    const col = out[b.side];
    while (col.length < b.round) col.push([]);
    col[b.round - 1].push(heat);
  }
  return out;
}
