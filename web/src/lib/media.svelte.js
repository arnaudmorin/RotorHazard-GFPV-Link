// Reactive media queries.
function media(query) {
  const mq = matchMedia(query);
  let matches = $state(mq.matches);
  mq.addEventListener('change', (e) => (matches = e.matches));
  return {
    get matches() {
      return matches;
    },
  };
}

/** Wide enough for the column bracket. */
export const wideScreen = media('(min-width: 900px)');
