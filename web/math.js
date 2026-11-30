// Dependency-free LaTeX math parser and DOM renderer for chat messages.
//
// Builds a plain-object AST and renders DOM nodes using createElement and
// textContent only (no innerHTML, no external fonts or scripts).

const SYMBOLS = {
  // Relations and comparisons
  le: '\u2264',
  leq: '\u2264',
  leqslant: '\u2264',
  ge: '\u2265',
  geq: '\u2265',
  geqslant: '\u2265',
  ne: '\u2260',
  neq: '\u2260',
  approx: '\u2248',
  equiv: '\u2261',
  sim: '\u223c',
  simeq: '\u2243',
  cong: '\u2245',
  propto: '\u221d',
  ll: '\u226a',
  gg: '\u226b',
  in: '\u2208',
  notin: '\u2209',
  ni: '\u220b',
  subset: '\u2282',
  subseteq: '\u2286',
  supset: '\u2283',
  supseteq: '\u2287',
  prec: '\u227a',
  preceq: '\u227c',
  succ: '\u227b',
  succeq: '\u227d',
  perp: '\u22a5',
  parallel: '\u2225',
  mid: '\u2223',
  // Binary operators
  pm: '\u00b1',
  mp: '\u2213',
  times: '\u00d7',
  cdot: '\u00b7',
  div: '\u00f7',
  ast: '\u2217',
  star: '\u22c6',
  circ: '\u2218',
  bullet: '\u2022',
  oplus: '\u2295',
  otimes: '\u2297',
  cup: '\u222a',
  cap: '\u2229',
  setminus: '\u2216',
  land: '\u2227',
  wedge: '\u2227',
  lor: '\u2228',
  vee: '\u2228',
  // Arrows
  to: '\u2192',
  rightarrow: '\u2192',
  leftarrow: '\u2190',
  gets: '\u2190',
  leftrightarrow: '\u2194',
  Rightarrow: '\u21d2',
  implies: '\u21d2',
  Leftarrow: '\u21d0',
  Leftrightarrow: '\u21d4',
  iff: '\u21d4',
  mapsto: '\u21a6',
  uparrow: '\u2191',
  downarrow: '\u2193',
  longrightarrow: '\u27f6',
  longleftarrow: '\u27f5',
  // Logic, sets, calculus, dots
  forall: '\u2200',
  exists: '\u2203',
  nexists: '\u2204',
  neg: '\u00ac',
  lnot: '\u00ac',
  emptyset: '\u2205',
  varnothing: '\u2205',
  infty: '\u221e',
  partial: '\u2202',
  nabla: '\u2207',
  dots: '\u2026',
  ldots: '\u2026',
  cdots: '\u22ef',
  vdots: '\u22ee',
  ddots: '\u22f1',
  sum: '\u2211',
  prod: '\u220f',
  int: '\u222b',
  oint: '\u222e',
  bigcup: '\u22c3',
  bigcap: '\u22c2',
  bigvee: '\u22c1',
  bigwedge: '\u22c0',
  bigoplus: '\u2a01',
  bigotimes: '\u2a02',
  prime: '\u2032',
  angle: '\u2220',
  triangle: '\u25b3',
  therefore: '\u2234',
  because: '\u2235',
  top: '\u22a4',
  bot: '\u22a5',
  ell: '\u2113',
  hbar: '\u210f',
  Re: '\u211c',
  Im: '\u2111',
  aleph: '\u2135',
  // Delimiters
  lfloor: '\u230a',
  rfloor: '\u230b',
  lceil: '\u2308',
  rceil: '\u2309',
  langle: '\u27e8',
  rangle: '\u27e9',
  vert: '|',
  Vert: '\u2016',
  lbrace: '{',
  rbrace: '}',
  backslash: '\\',
  // Greek lowercase
  alpha: '\u03b1',
  beta: '\u03b2',
  gamma: '\u03b3',
  delta: '\u03b4',
  epsilon: '\u03f5',
  varepsilon: '\u03b5',
  zeta: '\u03b6',
  eta: '\u03b7',
  theta: '\u03b8',
  vartheta: '\u03d1',
  iota: '\u03b9',
  kappa: '\u03ba',
  lambda: '\u03bb',
  mu: '\u03bc',
  nu: '\u03bd',
  xi: '\u03be',
  pi: '\u03c0',
  varpi: '\u03d6',
  rho: '\u03c1',
  varrho: '\u03f1',
  sigma: '\u03c3',
  varsigma: '\u03c2',
  tau: '\u03c4',
  upsilon: '\u03c5',
  phi: '\u03d5',
  varphi: '\u03c6',
  chi: '\u03c7',
  psi: '\u03c8',
  omega: '\u03c9',
  // Greek uppercase
  Gamma: '\u0393',
  Delta: '\u0394',
  Theta: '\u0398',
  Lambda: '\u039b',
  Xi: '\u039e',
  Pi: '\u03a0',
  Sigma: '\u03a3',
  Upsilon: '\u03a5',
  Phi: '\u03a6',
  Psi: '\u03a8',
  Omega: '\u03a9',
};

const BINARY_CMDS = new Set([
  'le', 'leq', 'leqslant', 'ge', 'geq', 'geqslant', 'ne', 'neq',
  'approx', 'equiv', 'sim', 'simeq', 'cong', 'propto', 'll', 'gg',
  'in', 'notin', 'ni', 'subset', 'subseteq', 'supset', 'supseteq',
  'prec', 'preceq', 'succ', 'succeq', 'mid',
  'pm', 'mp', 'times', 'cdot', 'div', 'ast', 'star', 'circ',
  'oplus', 'otimes', 'cup', 'cap', 'setminus', 'land', 'wedge', 'lor', 'vee',
  'to', 'rightarrow', 'leftarrow', 'gets', 'leftrightarrow',
  'Rightarrow', 'implies', 'Leftarrow', 'Leftrightarrow', 'iff', 'mapsto',
  'longrightarrow', 'longleftarrow',
]);

const BIG_OPS = new Set(['sum', 'prod', 'int', 'oint', 'bigcup', 'bigcap', 'bigvee', 'bigwedge', 'bigoplus', 'bigotimes']);

const FUNCTIONS = new Set([
  'min', 'max', 'inf', 'sup', 'lim', 'limsup', 'liminf',
  'arg', 'argmax', 'argmin', 'log', 'ln', 'lg', 'exp',
  'sin', 'cos', 'tan', 'cot', 'sec', 'csc', 'arcsin', 'arccos', 'arctan',
  'sinh', 'cosh', 'tanh', 'det', 'dim', 'ker', 'hom', 'deg', 'gcd', 'lcm',
  'Pr', 'mod', 'bmod', 'pmod', 'rank', 'tr', 'diag', 'sign', 'sgn', 'var', 'cov',
]);

const BLACKBOARD = {
  C: '\u2102',
  E: '\ud835\udd3c',
  F: '\ud835\udd3d',
  H: '\u210d',
  N: '\u2115',
  P: '\u2119',
  Q: '\u211a',
  R: '\u211d',
  Z: '\u2124',
};

const SIZING_CMDS = new Set([
  'left', 'right', 'big', 'Big', 'bigg', 'Bigg',
  'bigl', 'bigr', 'Bigl', 'Bigr', 'biggl', 'biggr', 'Biggl', 'Biggr',
  'middle', 'limits', 'nolimits', 'displaystyle', 'textstyle', 'scriptstyle',
]);

const TEXT_STYLES = {
  text: 'roman',
  textrm: 'roman',
  mathrm: 'roman',
  operatorname: 'roman',
  mathbf: 'bold',
  textbf: 'bold',
  boldsymbol: 'bold-italic',
  bm: 'bold-italic',
  mathit: 'italic',
  textit: 'italic',
  mathtt: 'mono',
  texttt: 'mono',
  mathsf: 'sans',
  mathcal: 'cal',
  mathbb: 'bb',
};

const ACCENTS = {
  hat: 'hat',
  widehat: 'hat',
  bar: 'bar',
  overline: 'bar',
  tilde: 'tilde',
  widetilde: 'tilde',
  vec: 'vec',
  dot: 'dot',
};

const SPACES = {
  ',': 'thin',
  ':': 'med',
  ';': 'med',
  ' ': 'med',
  '!': 'neg',
  quad: 'quad',
  qquad: 'qquad',
};

const ESCAPED_CHARS = {
  '{': '{',
  '}': '}',
  '%': '%',
  '$': '$',
  '#': '#',
  '&': '&',
  _: '_',
  '|': '\u2016',
};

function tokenize(src) {
  const tokens = [];
  let i = 0;
  const n = src.length;
  while (i < n) {
    const ch = src[i];
    if (/\s/.test(ch)) {
      while (i < n && /\s/.test(src[i])) i += 1;
      tokens.push({ t: 'sp', v: ' ' });
      continue;
    }
    if (ch === '\\') {
      if (i + 1 >= n) {
        tokens.push({ t: 'sym', v: '\\' });
        break;
      }
      const next = src[i + 1];
      if (next === '\\') {
        tokens.push({ t: 'nl' });
        i += 2;
        continue;
      }
      if (/[A-Za-z]/.test(next)) {
        let j = i + 2;
        while (j < n && /[A-Za-z]/.test(src[j])) j += 1;
        tokens.push({ t: 'cmd', v: src.slice(i + 1, j) });
        i = j;
        continue;
      }
      tokens.push({ t: 'cmd', v: next });
      i += 2;
      continue;
    }
    if (ch === '{' || ch === '}' || ch === '^' || ch === '_' || ch === '&') {
      tokens.push({ t: ch });
      i += 1;
      continue;
    }
    if (/[0-9]/.test(ch)) {
      let j = i + 1;
      while (j < n && /[0-9.]/.test(src[j])) j += 1;
      tokens.push({ t: 'num', v: src.slice(i, j) });
      i = j;
      continue;
    }
    if (/[A-Za-z]/.test(ch)) {
      tokens.push({ t: 'var', v: ch });
      i += 1;
      continue;
    }
    tokens.push({ t: 'ch', v: ch });
    i += 1;
  }
  return tokens;
}

const MAX_MATH_DEPTH = 16;

function parseMathTokens(tokens) {
  let pos = 0;

  const peek = () => tokens[pos];
  const next = () => tokens[pos++];
  const skipSpace = () => {
    while (pos < tokens.length && tokens[pos].t === 'sp') pos += 1;
  };

  function parseSeq(stopSet, depth) {
    const out = [];
    while (pos < tokens.length) {
      skipSpace();
      if (pos >= tokens.length) break;
      const tok = peek();
      if (stopSet && stopSet.has(tok.t)) break;
      if (tok.t === 'cmd' && tok.v === 'end') break;
      const item = parseScripted(depth);
      if (item) out.push(item);
    }
    return out;
  }

  function parseArg(depth) {
    skipSpace();
    if (pos >= tokens.length || depth > MAX_MATH_DEPTH) return { t: 'group', c: [] };
    const tok = peek();
    if (tok.t === '{') {
      next();
      const c = parseSeq(new Set(['}']), depth + 1);
      if (peek()?.t === '}') next();
      return { t: 'group', c };
    }
    return parseAtom(depth + 1) || { t: 'group', c: [] };
  }

  function parseRawTextArg() {
    skipSpace();
    if (pos >= tokens.length) return '';
    const tok = peek();
    if (tok.t === '{') {
      next();
      let depth = 1;
      const parts = [];
      while (pos < tokens.length && depth > 0) {
        const t = next();
        if (t.t === '{') {
          depth += 1;
          parts.push('{');
        } else if (t.t === '}') {
          depth -= 1;
          if (depth > 0) parts.push('}');
        } else if (t.t === 'sp') {
          parts.push(' ');
        } else if (t.t === 'cmd') {
          parts.push(SYMBOLS[t.v] || ESCAPED_CHARS[t.v] || (t.v === ' ' ? ' ' : t.v));
        } else if (t.v !== undefined) {
          parts.push(t.v);
        }
      }
      return parts.join('');
    }
    const t = next();
    return t?.v || '';
  }

  function parseOptionalBracket(depth) {
    skipSpace();
    if (peek()?.t !== 'ch' || peek().v !== '[') return null;
    next();
    const c = [];
    while (pos < tokens.length) {
      if (peek().t === 'ch' && peek().v === ']') {
        next();
        break;
      }
      const item = parseScripted(depth + 1);
      if (item) c.push(item);
    }
    return { t: 'group', c };
  }

  function parseEnvironment(depth) {
    const env = parseRawTextArg().trim();
    const rows = [];
    let row = [];
    while (pos < tokens.length) {
      const tok = peek();
      if (tok.t === 'cmd' && tok.v === 'end') {
        next();
        parseRawTextArg();
        break;
      }
      if (tok.t === 'nl') {
        next();
        rows.push(row);
        row = [];
        continue;
      }
      if (tok.t === '&') {
        next();
        continue;
      }
      const cell = parseSeq(new Set(['&', 'nl', '}']), depth + 1);
      row.push(cell);
      if (peek()?.t === '&') next();
      else if (peek()?.t === 'nl') {
        next();
        rows.push(row);
        row = [];
      } else if (peek()?.t === 'cmd' && peek().v === 'end') {
        next();
        parseRawTextArg();
        break;
      } else {
        break;
      }
    }
    if (row.length > 0) rows.push(row);
    return { t: 'matrix', kind: env, rows };
  }

  function parseAtom(depth) {
    skipSpace();
    if (pos >= tokens.length || depth > MAX_MATH_DEPTH) return null;
    const tok = next();
    if (tok.t === 'sp') return null;
    if (tok.t === '{') {
      const c = parseSeq(new Set(['}']), depth + 1);
      if (peek()?.t === '}') next();
      return { t: 'group', c };
    }
    if (tok.t === '}') return null;
    if (tok.t === 'var') return { t: 'var', v: tok.v };
    if (tok.t === 'num') return { t: 'num', v: tok.v };
    if (tok.t === 'nl') return { t: 'nl' };
    if (tok.t === 'ch') {
      if (tok.v === '-') return { t: 'op', v: '\u2212' };
      if ('=<>+'.includes(tok.v)) return { t: 'op', v: tok.v };
      if (tok.v === '\'') return { t: 'sym', v: '\u2032' };
      return { t: 'sym', v: tok.v };
    }
    if (tok.t === 'cmd') {
      const cmd = tok.v;
      if (SIZING_CMDS.has(cmd)) {
        // \left. and \right. are invisible delimiters.
        if ((cmd === 'left' || cmd === 'right') && peek()?.t === 'ch' && peek().v === '.') {
          next();
        }
        return null;
      }
      if (SPACES[cmd]) return { t: 'space', kind: SPACES[cmd] };
      if (ESCAPED_CHARS[cmd]) return { t: 'sym', v: ESCAPED_CHARS[cmd] };
      if (cmd === 'frac' || cmd === 'dfrac' || cmd === 'tfrac') {
        const num = parseArg(depth + 1);
        const den = parseArg(depth + 1);
        return { t: 'frac', num, den };
      }
      if (cmd === 'binom' || cmd === 'dbinom' || cmd === 'tbinom') {
        const num = parseArg(depth + 1);
        const den = parseArg(depth + 1);
        return { t: 'binom', num, den };
      }
      if (cmd === 'sqrt') {
        const idx = parseOptionalBracket(depth + 1);
        const body = parseArg(depth + 1);
        return { t: 'sqrt', index: idx, body };
      }
      if (cmd === 'begin') return parseEnvironment(depth + 1);
      if (TEXT_STYLES[cmd]) {
        const style = TEXT_STYLES[cmd];
        if (cmd === 'text' || cmd === 'textrm' || cmd === 'textbf' || cmd === 'textit' || cmd === 'texttt' || cmd === 'operatorname') {
          return { t: 'text', v: parseRawTextArg(), style };
        }
        const arg = parseArg(depth + 1);
        return { t: 'style', style, c: arg.t === 'group' ? arg.c : [arg] };
      }
      if (ACCENTS[cmd]) {
        return { t: 'accent', kind: ACCENTS[cmd], body: parseArg(depth + 1) };
      }
      if (FUNCTIONS.has(cmd)) return { t: 'func', v: cmd };
      if (SYMBOLS[cmd]) {
        if (BIG_OPS.has(cmd)) return { t: 'bigop', v: SYMBOLS[cmd] };
        if (BINARY_CMDS.has(cmd)) return { t: 'op', v: SYMBOLS[cmd] };
        return { t: 'sym', v: SYMBOLS[cmd] };
      }
      return { t: 'sym', v: '\\' + cmd };
    }
    return null;
  }

  function parseScripted(depth) {
    skipSpace();
    const base = parseAtom(depth);
    if (!base) return null;
    let sub = null;
    let sup = null;
    while (pos < tokens.length) {
      skipSpace();
      const tok = peek();
      if (!tok) break;
      if (tok.t === '_' && !sub) {
        next();
        sub = parseArg(depth + 1);
      } else if (tok.t === '^' && !sup) {
        next();
        sup = parseArg(depth + 1);
      } else if (tok.t === 'ch' && tok.v === '\'' && !sup) {
        let primes = '';
        while (peek()?.t === 'ch' && peek().v === '\'') {
          next();
          primes += '\u2032';
        }
        sup = { t: 'sym', v: primes };
      } else {
        break;
      }
    }
    if (sub || sup) return { t: 'script', base, sub, sup };
    return base;
  }

  return parseSeq(null, 0);
}

/** Parses a LaTeX math expression into an AST node list. */
export function parseMath(src) {
  return parseMathTokens(tokenize(String(src ?? '')));
}

function el(tag, className) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  return node;
}

function toBlackboard(text) {
  let out = '';
  for (const ch of text) out += BLACKBOARD[ch] || ch;
  return out;
}

function renderAstList(nodes, parent, style) {
  for (const node of nodes) renderAstNode(node, parent, style);
}

function renderAstNode(node, parent, style) {
  if (!node) return;
  switch (node.t) {
    case 'group':
      renderAstList(node.c, parent, style);
      break;
    case 'var': {
      if (style === 'bb') {
        const s = el('span', 'math-bb');
        s.textContent = toBlackboard(node.v);
        parent.appendChild(s);
        break;
      }
      const cls = style ? `math-style-${style}` : 'math-var';
      const s = el('span', cls);
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'num': {
      const s = el('span', 'math-num');
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'op': {
      const s = el('span', 'math-op');
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'bigop': {
      const s = el('span', 'math-bigop');
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'sym': {
      const s = el('span', 'math-sym');
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'func': {
      const s = el('span', 'math-func');
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'text': {
      const s = el('span', `math-text math-style-${node.style || 'roman'}`);
      s.textContent = node.v;
      parent.appendChild(s);
      break;
    }
    case 'style': {
      const s = el('span', `math-style-${node.style}`);
      renderAstList(node.c, s, node.style);
      parent.appendChild(s);
      break;
    }
    case 'space': {
      const s = el('span', `math-space math-space-${node.kind}`);
      parent.appendChild(s);
      break;
    }
    case 'nl':
      parent.appendChild(el('br'));
      break;
    case 'script': {
      const wrap = el('span', 'math-script');
      renderAstNode(node.base, wrap, style);
      if (node.sub && node.sup) {
        const stack = el('span', 'math-subsup');
        const sup = el('span', 'math-sup');
        renderAstNode(node.sup, sup, style);
        const sub = el('span', 'math-sub');
        renderAstNode(node.sub, sub, style);
        stack.append(sup, sub);
        wrap.appendChild(stack);
      } else if (node.sub) {
        const sub = el('sub', 'math-sub-inline');
        renderAstNode(node.sub, sub, style);
        wrap.appendChild(sub);
      } else if (node.sup) {
        const sup = el('sup', 'math-sup-inline');
        renderAstNode(node.sup, sup, style);
        wrap.appendChild(sup);
      }
      parent.appendChild(wrap);
      break;
    }
    case 'frac': {
      const frac = el('span', 'math-frac');
      const num = el('span', 'math-frac-num');
      renderAstNode(node.num, num, style);
      const den = el('span', 'math-frac-den');
      renderAstNode(node.den, den, style);
      frac.append(num, den);
      parent.appendChild(frac);
      break;
    }
    case 'binom': {
      const wrap = el('span', 'math-binom');
      const l = el('span', 'math-delim');
      l.textContent = '(';
      const body = el('span', 'math-binom-body');
      const num = el('span', 'math-binom-top');
      renderAstNode(node.num, num, style);
      const den = el('span', 'math-binom-bot');
      renderAstNode(node.den, den, style);
      body.append(num, den);
      const r = el('span', 'math-delim');
      r.textContent = ')';
      wrap.append(l, body, r);
      parent.appendChild(wrap);
      break;
    }
    case 'sqrt': {
      const wrap = el('span', 'math-sqrt');
      if (node.index) {
        const idx = el('sup', 'math-sqrt-idx');
        renderAstNode(node.index, idx, style);
        wrap.appendChild(idx);
      }
      const rad = el('span', 'math-sqrt-rad');
      rad.textContent = '\u221a';
      const body = el('span', 'math-sqrt-body');
      renderAstNode(node.body, body, style);
      wrap.append(rad, body);
      parent.appendChild(wrap);
      break;
    }
    case 'accent': {
      const wrap = el('span', `math-accent math-accent-${node.kind}`);
      renderAstNode(node.body, wrap, style);
      parent.appendChild(wrap);
      break;
    }
    case 'matrix': {
      const wrap = el('span', `math-matrix math-env-${node.kind || 'matrix'}`);
      const delims = {
        cases: ['{', ''],
        pmatrix: ['(', ')'],
        bmatrix: ['[', ']'],
        Bmatrix: ['{', '}'],
        vmatrix: ['|', '|'],
        Vmatrix: ['\u2016', '\u2016'],
      }[node.kind];
      if (delims && delims[0]) {
        const l = el('span', 'math-matrix-delim');
        l.textContent = delims[0];
        wrap.appendChild(l);
      }
      const table = el('span', 'math-matrix-grid');
      for (const row of node.rows) {
        const tr = el('span', 'math-matrix-row');
        for (const cell of row) {
          const td = el('span', 'math-matrix-cell');
          renderAstList(cell, td, style);
          tr.appendChild(td);
        }
        table.appendChild(tr);
      }
      wrap.appendChild(table);
      if (delims && delims[1]) {
        const r = el('span', 'math-matrix-delim');
        r.textContent = delims[1];
        wrap.appendChild(r);
      }
      parent.appendChild(wrap);
      break;
    }
    default:
      break;
  }
}

/** Renders a LaTeX math string into a safe DOM element. */
export function renderMath(src, display = false) {
  const wrap = el(display ? 'div' : 'span', display ? 'math math-block' : 'math');
  wrap.setAttribute('aria-label', String(src ?? '').trim());
  renderAstList(parseMath(src), wrap, '');
  return wrap;
}
