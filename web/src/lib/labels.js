// Text for tags, seeds and outcomes, shared by every screen.
import { t, ordinal } from './i18n.svelte.js';
import { races } from './model.js';

const TONES = { upper: 'var(--upper)', lower: 'var(--lower)', final: 'var(--final)' };

/** Skewed tag of a heat: "UPPER · R2", "FINAL", or "QUALIFIER · R3" (class name for other classes). */
export function heatTag(m, heat) {
  const b = m.bracket.get(heat.id);
  if (b) {
    const side = t(`side.${b.side}`);
    return { text: b.side === 'final' ? side : t('side.round', { side, round: b.round }), tone: TONES[b.side] };
  }
  const cls = m.classById.get(heat.class_id);
  if (!cls) return null;
  // Qualifier heats run once per round: the next run of a heat is round (runs so far + 1).
  const side = cls.kind === 'qualifier' ? t('class.qualifier') : cls.name;
  return { text: t('side.round', { side, round: races(m, heat.id).length + 1 }), tone: 'var(--muted)' };
}

/** "Race 8 · 4th" for a heat seed, "Qualification · 9th" for a class seed. */
export function seedLabel(m, seed) {
  if (!seed) return '';
  const src = seed.type === 'heat' ? m.heatById.get(seed.id)?.name : m.classById.get(seed.id)?.name;
  return t('seed', { heat: src ?? '?', rank: ordinal(seed.rank) });
}

export function outcomeLabel(o, position) {
  if (!o) return '';
  if (o === 'podium') return `P${position}`;
  return t(`outcome.${o}`);
}

export function outcomeColor(o, position) {
  if (o === 'adv') return 'var(--accent)';
  if (o === 'down') return 'var(--lower)';
  if (o === 'podium') return position <= 3 ? ['var(--gold)', 'var(--silver)', 'var(--bronze)'][position - 1] : 'var(--muted)';
  return 'var(--faint)';
}

/** "fai16de" -> "FAI 16 · double elimination" */
export function formatLabel(format) {
  const m = /^(fai|multigp)(\d+)(de|se)$/.exec(format || '');
  if (!m) return '';
  return `${m[1] === 'fai' ? 'FAI' : 'MultiGP'} ${m[2]} · ${t(`format.${m[3]}`)}`;
}

export function pilotName(m, pilotId) {
  return m.pilotById.get(pilotId)?.callsign ?? '?';
}
