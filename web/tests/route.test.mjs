import test from 'node:test';
import assert from 'node:assert/strict';

import { parseRoute, buildRouteUrl, routesEqual } from '../route.js';

test('parseRoute extracts repo, card and full-screen view from query string', () => {
  assert.deepEqual(parseRoute(''), { repo: '', card: '', expanded: false, hasRepo: false });
  assert.deepEqual(parseRoute('?repo=volcano-sh%2Fvolcano&card=card_1&view=full'), {
    repo: 'volcano-sh/volcano',
    card: 'card_1',
    expanded: true,
    hasRepo: true,
  });
  // view=full without an open card is normalized to expanded: false.
  assert.deepEqual(parseRoute('?repo=all&view=full'), {
    repo: '',
    card: '',
    expanded: false,
    hasRepo: true,
  });
});

test('buildRouteUrl encodes navigation state and preserves unrelated query parameters', () => {
  assert.equal(buildRouteUrl({ repo: '', card: '', expanded: false }, '', '/'), '/');
  assert.equal(
    buildRouteUrl({ repo: 'kubernetes/kubernetes', card: 'c42', expanded: true }, '?foo=1', '/'),
    '/?foo=1&repo=kubernetes%2Fkubernetes&card=c42&view=full',
  );
  // Closing a card strips both card and view while keeping repo and unrelated params.
  assert.equal(
    buildRouteUrl({ repo: 'kubernetes/kubernetes', card: '', expanded: true }, '?foo=1&repo=old&card=c42&view=full', '/'),
    '/?foo=1&repo=kubernetes%2Fkubernetes',
  );
});

test('routesEqual compares normalized routes case-insensitively on repo', () => {
  assert.equal(
    routesEqual(
      { repo: 'Volcano-SH/Volcano', card: 'c1', expanded: true },
      { repo: 'volcano-sh/volcano', card: 'c1', expanded: true },
    ),
    true,
  );
  assert.equal(
    routesEqual(
      { repo: 'volcano-sh/volcano', card: 'c1', expanded: false },
      { repo: 'volcano-sh/volcano', card: 'c1', expanded: true },
    ),
    false,
  );
  assert.equal(
    routesEqual(
      { repo: '', card: '', expanded: true },
      { repo: '', card: '', expanded: false },
    ),
    true,
  );
});
