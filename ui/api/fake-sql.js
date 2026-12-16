/**
 * A small SQL engine for the fake server: SELECT with expressions, aggregates, WHERE, GROUP BY, ORDER BY and LIMIT
 * over in-memory views. It stands in for the server's read-only query route in page tests and local development.
 */

const TOKEN = /\s*(?:('(?:[^']|'')*')|(\d+(?:\.\d+)?)|([A-Za-z_][A-Za-z0-9_]*)|(<=|>=|!=|<>|=|<|>|\+|-|\*|\/|\(|\)|,))/y;
const AGGREGATES = new Set(['count', 'sum', 'min', 'max', 'avg']);
const UNIT_MS = Object.freeze({ d: 86400000, h: 3600000, m: 60000 });

/** @typedef {{ t: string, v: any, l?: string }} Tok */
/** @typedef {any} Expr */

/** @param {string} sql @returns {Tok[]} */
export function lex(sql) {
  /** @type {Tok[]} */
  const out = [];
  let last = 0;
  while (last < sql.length) {
    TOKEN.lastIndex = last;
    const m = TOKEN.exec(sql);
    if (!m) {
      if (/^\s*$/.test(sql.slice(last))) break;
      throw new Error(`Unexpected character near "${sql.slice(last, last + 12).trim()}"`);
    }
    last = TOKEN.lastIndex;
    if (m[1] !== undefined) out.push({ t: 'str', v: m[1].slice(1, -1).replace(/''/g, "'") });
    else if (m[2] !== undefined) out.push({ t: 'num', v: Number(m[2]) });
    else if (m[3] !== undefined) out.push({ t: 'id', v: m[3], l: m[3].toLowerCase() });
    else out.push({ t: 'op', v: m[4] });
  }
  return out;
}

class Parser {
  #t;
  #i = 0;
  /** @param {Tok[]} tokens */
  constructor(tokens) {
    this.#t = tokens;
  }

  #kw(/** @type {string} */ k) {
    const t = this.#t[this.#i];
    return t?.t === 'id' && t.l === k;
  }
  #eatKw(/** @type {string} */ k) {
    if (!this.#kw(k)) return false;
    this.#i++;
    return true;
  }
  #needKw(/** @type {string} */ k) {
    if (!this.#eatKw(k)) throw new Error(`Expected ${k.toUpperCase()}${this.#t[this.#i] ? ` near "${this.#t[this.#i].v}"` : ' at the end'}`);
  }
  #eatOp(/** @type {string} */ o) {
    const t = this.#t[this.#i];
    if (t?.t !== 'op' || t.v !== o) return false;
    this.#i++;
    return true;
  }
  #needOp(/** @type {string} */ o) {
    if (!this.#eatOp(o)) throw new Error(`Expected "${o}"`);
  }

  /** @returns {Expr} */
  #call(/** @type {string} */ name) {
    const fn = { t: 'fn', n: name, args: /** @type {Expr[]} */ ([]), star: false };
    if (this.#eatOp('*')) fn.star = true;
    else if (this.#t[this.#i]?.v !== ')') {
      fn.args.push(this.#or());
      while (this.#eatOp(',')) fn.args.push(this.#or());
    }
    this.#needOp(')');
    return fn;
  }
  /** @returns {Expr} */
  #primary() {
    const t = this.#t[this.#i];
    if (!t) throw new Error('Unexpected end of query');
    if (t.t === 'num' || t.t === 'str') {
      this.#i++;
      return { t: 'lit', v: t.v };
    }
    if (this.#eatOp('(')) {
      const e = this.#or();
      this.#needOp(')');
      return e;
    }
    if (t.t !== 'id') throw new Error(`Unexpected "${t.v}"`);
    this.#i++;
    return this.#eatOp('(') ? this.#call(/** @type {string} */ (t.l)) : { t: 'col', n: t.v };
  }
  /** @returns {Expr} */
  #add() {
    let l = this.#primary();
    for (;;) {
      const t = this.#t[this.#i];
      if (t?.t !== 'op' || (t.v !== '+' && t.v !== '-')) return l;
      this.#i++;
      l = { t: 'bin', op: t.v, l, r: this.#primary() };
    }
  }
  /** @returns {Expr} */
  #cmp() {
    const l = this.#add();
    const t = this.#t[this.#i];
    if (t?.t === 'op' && /^(=|!=|<>|<|>|<=|>=)$/.test(t.v)) {
      this.#i++;
      return { t: 'bin', op: t.v === '<>' ? '!=' : t.v, l, r: this.#add() };
    }
    const neg = this.#eatKw('not');
    if (this.#eatKw('like')) return { t: 'like', e: l, p: this.#add(), neg };
    if (this.#eatKw('in')) return { t: 'in', e: l, list: this.#list(), neg };
    if (neg) throw new Error('Expected LIKE or IN after NOT');
    if (this.#eatKw('is')) {
      const n = this.#eatKw('not');
      this.#needKw('null');
      return { t: 'null', e: l, neg: n };
    }
    return l;
  }
  #list() {
    this.#needOp('(');
    const list = [this.#add()];
    while (this.#eatOp(',')) list.push(this.#add());
    this.#needOp(')');
    return list;
  }
  /** @returns {Expr} */
  #not() {
    return this.#eatKw('not') ? { t: 'not', e: this.#not() } : this.#cmp();
  }
  /** @returns {Expr} */
  #and() {
    let l = this.#not();
    while (this.#eatKw('and')) l = { t: 'bin', op: 'and', l, r: this.#not() };
    return l;
  }
  /** @returns {Expr} */
  #or() {
    let l = this.#and();
    while (this.#eatKw('or')) l = { t: 'bin', op: 'or', l, r: this.#and() };
    return l;
  }
  #items() {
    const sel = [];
    do {
      if (this.#eatOp('*')) sel.push({ star: true });
      else {
        const e = this.#or();
        const alias = this.#eatKw('as') ? this.#t[this.#i++].v : label(e);
        sel.push({ e, alias });
      }
    } while (this.#eatOp(','));
    return sel;
  }
  #exprList(/** @type {boolean} */ order) {
    const out = [];
    do {
      const e = this.#or();
      const desc = this.#eatKw('desc');
      if (!desc) this.#eatKw('asc');
      out.push(order ? { e, desc } : e);
    } while (this.#eatOp(','));
    return out;
  }

  /** @param {number} max */
  parse(max) {
    this.#needKw('select');
    const sel = this.#items();
    this.#needKw('from');
    const from = this.#t[this.#i++];
    if (from?.t !== 'id') throw new Error('Expected a view name after FROM');
    const q = { sel, from: /** @type {string} */ (from.l), where: /** @type {Expr} */ (null), group: /** @type {Expr[]} */ ([]), order: /** @type {any[]} */ ([]), limit: max };
    if (this.#eatKw('where')) q.where = this.#or();
    if (this.#eatKw('group')) {
      this.#needKw('by');
      q.group = this.#exprList(false);
    }
    if (this.#eatKw('order')) {
      this.#needKw('by');
      q.order = this.#exprList(true);
    }
    if (this.#eatKw('limit')) {
      const n = this.#t[this.#i++];
      if (n?.t !== 'num') throw new Error('LIMIT needs a number');
      q.limit = Math.min(max, n.v);
    }
    if (this.#i < this.#t.length) throw new Error(`Unexpected "${this.#t[this.#i].v}"`);
    return q;
  }
}

/** @param {Expr} e @returns {string} */
function label(e) {
  if (e.t === 'col') return e.n;
  if (e.t === 'fn') return `${e.n}${e.star ? '(*)' : `(${e.args.map(label).join(', ')})`}`;
  return 'expr';
}
/** @param {Expr} e @returns {boolean} */
const hasAgg = (e) => Boolean(e) && ((e.t === 'fn' && AGGREGATES.has(e.n)) || hasAgg(e.l) || hasAgg(e.r));

/** @param {string} s @returns {number | null} */
const duration = (s) => {
  const m = /^(\d+)\s*([dhm])$/.exec(s);
  return m ? Number(m[1]) * UNIT_MS[/** @type {'d' | 'h' | 'm'} */ (m[2])] : null;
};
/** @param {unknown} v */
const empty = (v) => v === null || v === undefined || v === '';

/** @param {Expr} e @param {Record<string, any>} row @param {Record<string, any>[] | null} grp */
function aggregate(e, row, grp) {
  if (!grp) throw new Error(`Aggregate ${e.n}() needs GROUP BY or a plain aggregate query`);
  const vals = e.star ? grp : grp.map((g) => evaluate(e.args[0], g, null));
  if (e.n === 'count') return vals.length;
  const nums = vals.filter((v) => !empty(v));
  if (!nums.length) return null;
  if (e.n === 'min') return nums.reduce((a, b) => (a < b ? a : b));
  if (e.n === 'max') return nums.reduce((a, b) => (a > b ? a : b));
  const sum = nums.reduce((a, b) => a + Number(b), 0);
  return e.n === 'sum' ? sum : Number((sum / nums.length).toFixed(2));
}

/** @param {Expr} e @param {Record<string, any>} row @param {Record<string, any>[] | null} grp @param {number} now */
function binary(e, row, grp, now) {
  if (e.op === 'and') return evaluate(e.l, row, grp, now) && evaluate(e.r, row, grp, now);
  if (e.op === 'or') return evaluate(e.l, row, grp, now) || evaluate(e.r, row, grp, now);
  const a = evaluate(e.l, row, grp, now);
  let b = evaluate(e.r, row, grp, now);
  if ((e.op === '-' || e.op === '+') && typeof b === 'string' && duration(b) !== null) b = duration(b);
  const ops = { '=': a == b, '!=': a != b, '<': a < b, '>': a > b, '<=': a <= b, '>=': a >= b, '+': a + b, '-': a - b };
  return ops[/** @type {keyof typeof ops} */ (e.op)];
}

/** @param {string} p A LIKE pattern. */
const likeRegex = (p) => new RegExp(`^${p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/%/g, '.*').replace(/_/g, '.')}$`, 'i');

/** @param {Expr} e @param {Record<string, any>} row @param {Record<string, any>[] | null} grp @param {number} now */
function call(e, row, grp, now) {
  if (e.n === 'now') return now;
  if (e.n === 'lower') return String(evaluate(e.args[0], row, grp, now)).toLowerCase();
  if (AGGREGATES.has(e.n)) return aggregate(e, row, grp);
  throw new Error(`Unknown function ${e.n}()`);
}

/** @param {Expr} e @param {Record<string, any>} row @param {Record<string, any>[] | null} grp @param {number} [now] @returns {any} */
function evaluate(e, row, grp, now = Date.now()) {
  const sub = (/** @type {Expr} */ x) => evaluate(x, row, grp, now);
  /** @type {Record<string, () => any>} */
  const by = {
    lit: () => e.v,
    col: () => {
      if (!(e.n in row)) throw new Error(`Unknown column "${e.n}"`);
      return row[e.n];
    },
    not: () => !sub(e.e),
    null: () => empty(sub(e.e)) !== e.neg,
    like: () => likeRegex(String(sub(e.p))).test(String(sub(e.e))) !== e.neg,
    in: () => e.list.some((/** @type {Expr} */ z) => sub(z) == sub(e.e)) !== e.neg,
    fn: () => call(e, row, grp, now),
  };
  return (by[e.t] ?? (() => binary(e, row, grp, now)))();
}

/** @param {any[]} order @param {Record<string, any>} x @param {Record<string, any>} y */
function compareRows(order, x, y) {
  for (const o of order) {
    const a = o.e.t === 'col' && o.e.n in x ? x[o.e.n] : evaluate(o.e, x, null);
    const b = o.e.t === 'col' && o.e.n in y ? y[o.e.n] : evaluate(o.e, y, null);
    if (a !== b) return (a < b ? -1 : 1) * (o.desc ? -1 : 1);
  }
  return 0;
}

/**
 * @typedef {{ columns: string[], rows: Record<string, any>[] }} Table
 * @param {string} sql
 * @param {Record<string, Table>} views
 * @param {{ maxRows: number, now: number }} limits
 * @returns {{ columns: string[], rows: any[][], truncated: boolean }}
 */
export function runSql(sql, views, { maxRows, now }) {
  const q = new Parser(lex(sql)).parse(maxRows);
  const view = views[q.from];
  if (!view) throw new Error(`Unknown view "${q.from}". Views: ${Object.keys(views).join(', ')}`);
  const rows = view.rows.filter((r) => !q.where || evaluate(q.where, r, null, now));
  const agg = q.sel.some((s) => s.e && hasAgg(s.e)) || q.group.length > 0;
  if (!agg) rows.sort((x, y) => compareRows(q.order, x, y));
  const star = q.sel.length === 1 && q.sel[0].star;
  const columns = star ? [...view.columns] : q.sel.map((s) => s.alias);
  const out = star ? rows : agg ? grouped(q, rows, now).sort((x, y) => compareRows(q.order, x, y)) : rows.map((r) => project(q, r, now));
  return { columns, rows: out.slice(0, q.limit).map((r) => columns.map((c) => r[c] ?? null)), truncated: out.length > q.limit };
}

/** @param {any} q @param {Record<string, any>} row @param {number} now */
const project = (q, row, now) => Object.fromEntries(q.sel.map((/** @type {any} */ s) => [s.alias, evaluate(s.e, row, null, now)]));

/** @param {any} q @param {Record<string, any>[]} rows @param {number} now */
function grouped(q, rows, now) {
  /** @type {Map<string, Record<string, any>[]>} */
  const groups = new Map();
  for (const r of rows) {
    const key = q.group.map((/** @type {Expr} */ g) => evaluate(g, r, null, now)).join('\u0001');
    groups.set(key, [...(groups.get(key) ?? []), r]);
  }
  if (!q.group.length && !groups.size) groups.set('', []);
  return [...groups.values()].map((g) => Object.fromEntries(q.sel.map((/** @type {any} */ s) => [s.alias, evaluate(s.e, g[0] ?? {}, g, now)])));
}
