// URL route parsing and building for browser history and multi-tab links.

/**
 * Parses navigation state from a query string such as window.location.search.
 * `hasRepo` distinguishes an explicit repo parameter from a bare root URL.
 */
export function parseRoute(search = '') {
  const params = new URLSearchParams(search || '');
  const hasRepo = params.has('repo');
  const rawRepo = (params.get('repo') || '').trim();
  const repo = rawRepo.toLowerCase() === 'all' ? '' : rawRepo;
  const card = (params.get('card') || '').trim();
  const expanded = Boolean(card && params.get('view') === 'full');
  return { repo, card, expanded, hasRepo };
}

/**
 * Builds a relative URL for the given navigation state while keeping any
 * unrelated query parameters intact.
 */
export function buildRouteUrl(route, currentSearch = '', pathname = '/') {
  const params = new URLSearchParams(currentSearch || '');
  const repo = (route && route.repo ? String(route.repo) : '').trim();
  const card = (route && route.card ? String(route.card) : '').trim();
  const expanded = Boolean(card && route && route.expanded);

  if (repo) params.set('repo', repo);
  else params.delete('repo');

  if (card) params.set('card', card);
  else params.delete('card');

  if (expanded) params.set('view', 'full');
  else params.delete('view');

  const qs = params.toString();
  return qs ? `${pathname || '/'}?${qs}` : pathname || '/';
}

/** Reports whether two navigation states represent the same view. */
export function routesEqual(a, b) {
  if (!a || !b) return false;
  const cardA = (a.card || '').trim();
  const cardB = (b.card || '').trim();
  return (
    (a.repo || '').trim().toLowerCase() === (b.repo || '').trim().toLowerCase() &&
    cardA === cardB &&
    Boolean(cardA && a.expanded) === Boolean(cardB && b.expanded)
  );
}
