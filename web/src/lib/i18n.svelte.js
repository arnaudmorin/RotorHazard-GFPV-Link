// English / French. Language follows the browser, can be switched, and is remembered.
import { load, save } from './storage.js';

const en = {
  'nav.live': 'Live',
  'nav.me': 'Me',
  'nav.bracket': 'Bracket',
  'nav.results': 'Results',
  'sync.updated': 'Updated {age} ago',
  'sync.offline': 'Offline · retrying',
  'sync.loading': 'Loading…',
  'home.title': 'Race days',
  'home.empty': 'No race day is published right now.',
  'home.error': 'Could not load the race days.',
  'home.live': 'Live',
  'home.locked': 'Finished',
  'home.archived': 'Archived',
  'event.notfound': 'This race day does not exist or was removed.',
  'event.allEvents': 'All race days',
  'event.retry': 'Retry',
  'state.racing': 'Racing',
  'state.staging': 'Staging',
  'state.done': 'Finished',
  'state.idle': 'Ready',
  'live.now': 'Now racing',
  'live.current': 'Current heat',
  'live.finished': 'Just finished',
  'live.next': 'Next up',
  'live.deck': 'On deck',
  'live.waiting': 'Waiting for the race director to pick a heat.',
  'live.noNext': 'No more heats scheduled.',
  'live.empty': 'Nothing published yet. Heats show up here once the timer syncs.',
  'side.upper': 'Upper',
  'side.lower': 'Lower',
  'side.final': 'Final',
  'side.round': '{side} · R{round}',
  'class.qualifier': 'Qualifier',
  'outcome.adv': '▲ Adv',
  'outcome.down': '▼ To lower',
  'outcome.out': '✕ Out',
  'seed': '{heat} · {rank}',
  'tbd': 'TBD',
  'me.who': 'Who are you?',
  'me.whoHint': 'Pick your callsign to follow your heats. It stays on this phone.',
  'me.search': 'Search callsign',
  'me.noMatch': 'No pilot matches “{q}”.',
  'me.noPilots': 'No pilots published yet.',
  'me.you': '★ You',
  'me.change': 'Change',
  'me.isMe': 'This is me',
  'me.nextRace': 'Your next race',
  'me.upNow': 'You’re up now',
  'me.aheadOne': '1 heat before you',
  'me.ahead': '{n} heats before you',
  'me.getReady': 'Get your quad ready',
  'me.noNext': 'No heat scheduled for you right now.',
  'me.races': 'Your races',
  'me.live': 'live',
  'pilot.nextRace': 'Next race',
  'pilot.upNow': 'Up now',
  'pilot.aheadOne': '1 heat to go',
  'pilot.ahead': '{n} heats to go',
  'pilot.races': 'Races',
  'pilot.unknown': 'This pilot is not in this race day.',
  'pilot.back': 'Back',
  'races.none': 'No results yet.',
  'stat.rank': 'Rank',
  'stat.bestLap': 'Best lap',
  'stat.races': 'Races',
  'status.out': 'Eliminated',
  'status.podium': 'Final · P{n}',
  'status.upper': 'Upper bracket',
  'status.lower': 'Lower bracket',
  'status.final': 'In the final',
  'status.seed': 'Seed {n}',
  'results.ranking': 'Ranking',
  'results.races': 'Race results',
  'results.noRanking': 'No ranking yet.',
  'results.noClasses': 'No classes published yet.',
  'race.round': 'Round {n}',
  'race.laps': 'Laps',
  'race.total': 'Total',
  'race.best': 'Best',
  'race.tentative': 'Expected from results, confirmed when the heat starts',
  'bracket.soon': 'The bracket view is on its way. Heats of the bracket already show on Live and Me.',
};

const fr = {
  'nav.live': 'Direct',
  'nav.me': 'Moi',
  'nav.bracket': 'Tableau',
  'nav.results': 'Résultats',
  'sync.updated': 'Mis à jour il y a {age}',
  'sync.offline': 'Hors ligne · nouvel essai',
  'sync.loading': 'Chargement…',
  'home.title': 'Journées de course',
  'home.empty': 'Aucune journée de course publiée pour le moment.',
  'home.error': 'Impossible de charger les journées de course.',
  'home.live': 'En direct',
  'home.locked': 'Terminée',
  'home.archived': 'Archivée',
  'event.notfound': 'Cette journée de course n’existe pas ou a été supprimée.',
  'event.allEvents': 'Toutes les journées',
  'event.retry': 'Réessayer',
  'state.racing': 'En course',
  'state.staging': 'Départ imminent',
  'state.done': 'Terminée',
  'state.idle': 'Prête',
  'live.now': 'En piste',
  'live.current': 'Série en cours',
  'live.finished': 'Vient de finir',
  'live.next': 'Ensuite',
  'live.deck': 'À suivre',
  'live.waiting': 'En attente du choix de la série par le directeur de course.',
  'live.noNext': 'Plus aucune série prévue.',
  'live.empty': 'Rien de publié pour l’instant. Les séries apparaissent dès la synchro du chrono.',
  'side.upper': 'Winner',
  'side.lower': 'Loser',
  'side.final': 'Finale',
  'side.round': '{side} · T{round}',
  'class.qualifier': 'Qualifs',
  'outcome.adv': '▲ Qualifié',
  'outcome.down': '▼ Vers loser',
  'outcome.out': '✕ Éliminé',
  'seed': '{heat} · {rank}',
  'tbd': 'À venir',
  'me.who': 'Qui es-tu ?',
  'me.whoHint': 'Choisis ton callsign pour suivre tes séries. Il reste enregistré sur ce téléphone.',
  'me.search': 'Chercher un callsign',
  'me.noMatch': 'Aucun pilote ne correspond à « {q} ».',
  'me.noPilots': 'Aucun pilote publié pour le moment.',
  'me.you': '★ Toi',
  'me.change': 'Changer',
  'me.isMe': 'C’est moi',
  'me.nextRace': 'Ta prochaine série',
  'me.upNow': 'C’est ton tour',
  'me.aheadOne': '1 série avant toi',
  'me.ahead': '{n} séries avant toi',
  'me.getReady': 'Prépare ton drone',
  'me.noNext': 'Aucune série prévue pour toi pour le moment.',
  'me.races': 'Tes séries',
  'me.live': 'en cours',
  'pilot.nextRace': 'Prochaine série',
  'pilot.upNow': 'En piste maintenant',
  'pilot.aheadOne': 'Encore 1 série',
  'pilot.ahead': 'Encore {n} séries',
  'pilot.races': 'Séries',
  'pilot.unknown': 'Ce pilote ne participe pas à cette journée.',
  'pilot.back': 'Retour',
  'races.none': 'Pas encore de résultat.',
  'stat.rank': 'Classement',
  'stat.bestLap': 'Meilleur tour',
  'stat.races': 'Séries',
  'status.out': 'Éliminé',
  'status.podium': 'Finale · P{n}',
  'status.upper': 'Tableau winner',
  'status.lower': 'Tableau loser',
  'status.final': 'En finale',
  'status.seed': 'Tête de série {n}',
  'results.ranking': 'Classement',
  'results.races': 'Résultats des séries',
  'results.noRanking': 'Pas encore de classement.',
  'results.noClasses': 'Aucune classe publiée pour le moment.',
  'race.round': 'Manche {n}',
  'race.laps': 'Tours',
  'race.total': 'Total',
  'race.best': 'Meilleur',
  'race.tentative': 'Déduit des résultats, confirmé au lancement de la série',
  'bracket.soon': 'La vue tableau arrive. Les séries du tableau sont déjà visibles dans Direct et Moi.',
};

const dicts = { en, fr };

function initial() {
  const saved = load('gfpv.lang');
  if (saved && dicts[saved]) return saved;
  return (navigator.language || 'en').toLowerCase().startsWith('fr') ? 'fr' : 'en';
}

const start = initial();
let lang = $state(start);
document.documentElement.lang = start;

export const i18n = {
  get lang() {
    return lang;
  },
  set lang(v) {
    if (!dicts[v]) return;
    lang = v;
    document.documentElement.lang = v;
    save('gfpv.lang', v);
  },
};

export function t(key, vars) {
  const s = dicts[lang][key] ?? en[key] ?? key;
  return vars ? s.replace(/\{(\w+)\}/g, (_, k) => (vars[k] ?? '')) : s;
}

/** 1 -> "1st" / "1er", 2 -> "2nd" / "2e" */
export function ordinal(n) {
  if (lang === 'fr') return n === 1 ? '1er' : `${n}e`;
  const s = n % 100 >= 11 && n % 100 <= 13 ? 'th' : ['th', 'st', 'nd', 'rd'][n % 10] || 'th';
  return `${n}${s}`;
}
