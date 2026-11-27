// Display formatting. Times arrive as integer milliseconds.

/** 19842 -> "19.842", 81004 -> "1:21.004", null -> "—" */
export function ms(value) {
  if (value == null || !Number.isFinite(value)) return '—';
  const total = Math.round(value);
  const minutes = Math.floor(total / 60000);
  const rest = total - minutes * 60000;
  const seconds = (rest / 1000).toFixed(3);
  return minutes > 0 ? `${minutes}:${seconds.padStart(6, '0')}` : seconds;
}

/** Channel number from a frequency label ("R3" -> 3, "F4" -> 4), else null. */
export function channel(label) {
  const m = /(\d+)\s*$/.exec(label || '');
  return m ? Number(m[1]) : null;
}

/** CSS colour var for a frequency chip. */
export function chipColor(freq) {
  const ch = freq ? channel(freq.label) : null;
  return ch && ch >= 1 && ch <= 8 ? `var(--ch-${ch})` : 'var(--ch-none)';
}

/** Colour for a finishing position edge bar. */
export function podiumColor(position) {
  return position === 1 ? 'var(--gold)' : position === 2 ? 'var(--silver)' : position === 3 ? 'var(--bronze)' : 'var(--track)';
}

/** "3s", "2 min", "1 h" — compact age for the sync indicator. */
export function age(msAgo) {
  const s = Math.max(0, Math.round(msAgo / 1000));
  if (s < 60) return `${s}s`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min`;
  return `${Math.round(m / 60)} h`;
}
