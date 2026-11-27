import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
  buildModel,
  entries,
  nextHeatFor,
  outcome,
  runningOrder,
  bracketStatus,
  pilotResults,
  bestLap,
  heatStatus,
  feeds,
  feeders,
  bracketLayout,
} from './model.js';
import { ms, channel } from './format.js';

// Same fixture the PHP tests push: qualifier (heats 101-104) + FAI 16 DE (heats 201-214),
// races 1-6 done, Race 7 (heat 207) racing.
const raw = JSON.parse(readFileSync(new URL('../../../server/tests/fixtures/snapshot_raceday.json', import.meta.url)));
const m = buildModel(raw);
const heat = (id) => m.heatById.get(id);

describe('bracket inference (FAI 16 double elimination)', () => {
  it('finds side and round of every race', () => {
    const got = Object.fromEntries([...m.bracket].map(([id, b]) => [id, `${b.side}${b.round ?? ''}`]));
    expect(got).toEqual({
      201: 'upper1', 202: 'upper1', 203: 'upper1', 204: 'upper1',
      205: 'lower1', 206: 'lower1',
      207: 'upper2', 208: 'upper2',
      209: 'lower2', 210: 'lower2',
      211: 'lower3', 212: 'upper3',
      213: 'lower4',
      214: 'final',
    });
  });

  it('qualifier heats are not part of a bracket', () => {
    expect(m.bracket.has(101)).toBe(false);
  });

  it('maps positions to outcomes', () => {
    expect(outcome(m, heat(201), 1)).toBe('adv');
    expect(outcome(m, heat(201), 3)).toBe('down');
    expect(outcome(m, heat(205), 1)).toBe('adv');
    expect(outcome(m, heat(205), 3)).toBe('out');
    expect(outcome(m, heat(214), 2)).toBe('podium');
    expect(outcome(m, heat(101), 1)).toBe(null);
  });
});

describe('entries', () => {
  it('keeps assigned pilots and resolves seeds from finished races', () => {
    const e = entries(m, heat(209));
    expect(e.map((x) => x.pilotId)).toEqual([null, 14, 10, null]); // 208 and 207 not raced yet
    expect(e[0].seed).toEqual({ type: 'heat', id: 208, rank: 4 });
  });

  it('marks pilots resolved from seeds as tentative', () => {
    // Strip the assigned pilots of Race 9 as RH does before the heat is set.
    const copy = structuredClone(raw);
    copy.heats.find((h) => h.id === 209).slots.forEach((s) => (s.pilot_id = null));
    const e = entries(buildModel(copy), copy.heats.find((h) => h.id === 209));
    const race6 = raw.races.find((r) => r.heat_id === 206);
    expect(e[1].pilotId).toBe(race6.results.find((r) => r.position === 2).pilot_id);
    expect(e[1].tentative).toBe(true);
  });
});

describe('running order', () => {
  it('lists the unraced bracket heats after the current one', () => {
    const { current, upcoming } = runningOrder(m);
    expect(current.id).toBe(207);
    expect(upcoming.map((h) => h.id)).toEqual([208, 209, 210, 211, 212, 213, 214]);
  });

  it('wraps qualifier heats for the next round while no later class exists', () => {
    const copy = structuredClone(raw);
    copy.classes = copy.classes.filter((c) => c.id === 1);
    copy.heats = copy.heats.filter((h) => h.class_id === 1);
    copy.races = copy.races.filter((r) => r.class_id === 1);
    copy.live = { current_heat_id: 102, state: 'idle', updated_at: 0 };
    expect(runningOrder(buildModel(copy)).upcoming.map((h) => h.id)).toEqual([103, 104, 101]);
  });

  it('does not wrap the qualifier once the bracket exists', () => {
    const copy = structuredClone(raw);
    copy.live = { current_heat_id: 103, state: 'idle', updated_at: 0 };
    expect(runningOrder(buildModel(copy)).upcoming.map((h) => h.id).slice(0, 2)).toEqual([104, 207]);
  });
});

describe('pilot views', () => {
  it('finds the next heat and the heats before it', () => {
    const next = nextHeatFor(m, 14);
    expect(next.heat.id).toBe(209);
    expect(next.ahead).toBe(2);
    expect(next.before.map((h) => h.id)).toEqual([207, 208]);
  });

  it('reports ahead = 0 for pilots in the current heat', () => {
    const pid = heat(207).slots[0].pilot_id;
    expect(nextHeatFor(m, pid).ahead).toBe(0);
  });

  it('lists results newest first and finds the best lap', () => {
    const list = pilotResults(m, 14);
    expect(list.length).toBeGreaterThan(1);
    expect(list[0].heat.id).toBe(206);
    const best = Math.min(...list.map((x) => x.result.best_lap_ms));
    expect(bestLap(m, 14)).toBe(best);
  });

  it('knows bracket status', () => {
    expect(bracketStatus(m, 14, 2)).toEqual({ side: 'lower', status: 'in' });
    const out = raw.races.find((r) => r.heat_id === 205).results.find((r) => r.position === 4).pilot_id;
    expect(bracketStatus(m, out, 2).status).toBe('out');
  });
});

describe('format', () => {
  it('formats lap times', () => {
    expect(ms(19842)).toBe('19.842');
    expect(ms(81004)).toBe('1:21.004');
    expect(ms(60000)).toBe('1:00.000');
    expect(ms(null)).toBe('—');
  });

  it('reads channel numbers', () => {
    expect(channel('R3')).toBe(3);
    expect(channel('F4')).toBe(4);
    expect(channel('—')).toBe(null);
  });
});

describe('bracket layout', () => {
  it('groups heats by side and round', () => {
    const l = bracketLayout(m, 2);
    expect(l.upper.map((r) => r.map((h) => h.id))).toEqual([[201, 202, 203, 204], [207, 208], [212]]);
    expect(l.lower.map((r) => r.map((h) => h.id))).toEqual([[205, 206], [209, 210], [211], [213]]);
    expect(l.final.map((h) => h.id)).toEqual([214]);
    expect([l.done, l.total]).toEqual([6, 14]);
  });

  it('knows where finishers go and where pilots come from', () => {
    expect(feeds(m, heat(207)).map((f) => [f.heat.id, f.ranks])).toEqual([[209, [3]], [210, [4]], [212, [1, 2]]]);
    expect(feeds(m, heat(214))).toEqual([]);
    expect(feeders(m, heat(214)).map((h) => h.id).sort()).toEqual([212, 213]);
  });

  it('gives each heat a status', () => {
    expect(heatStatus(m, heat(201))).toBe('done');
    expect(heatStatus(m, heat(207))).toBe('live');
    expect(heatStatus(m, heat(208))).toBe('next');
    expect(heatStatus(m, heat(214))).toBe('pending');
  });
});
