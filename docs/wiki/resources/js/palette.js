// ⌘K command palette: FlexSearch over /search-index.json.
//
// Fields and weights mirror the docs corpus the Go side emits:
// title 10, aliases 6, summary 5, tags 4, infobox 3, body 1.
// Query syntax: `foo bar` full-text, `tag:foo` restricts to that tag.

import { Document } from 'flexsearch';

const WEIGHTS = { title: 10, aliases: 6, summary: 5, tags: 4, infobox: 3, body: 1 };
const FIELDS = Object.keys(WEIGHTS);

function parse(raw) {
  const tags = [];
  const text = String(raw)
    .replace(/\btag:(\S+)/gi, (_, t) => {
      tags.push(t.toLowerCase());
      return ' ';
    })
    .replace(/\s+/g, ' ')
    .trim();
  return { tags, text };
}

function hasTag(doc, filters) {
  if (filters.length === 0) return true;
  const docTags = String(doc.tags || '').toLowerCase().split('|');
  return filters.every((needle) => docTags.some((t) => t.includes(needle)));
}

function snippet(doc, text) {
  const needle = String(text).toLowerCase();
  if (!needle) return doc.summary || '';
  if (doc.summary && doc.summary.toLowerCase().includes(needle)) return doc.summary;
  const body = doc.body || '';
  const at = body.toLowerCase().indexOf(needle);
  if (at === -1) return doc.summary || body.slice(0, 140);
  const start = Math.max(0, at - 40);
  const end = Math.min(body.length, at + needle.length + 80);
  return (start > 0 ? '…' : '') + body.slice(start, end) + (end < body.length ? '…' : '');
}

const ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
const escapeHTML = (s) => String(s).replace(/[&<>"']/g, (c) => ESCAPES[c]);
const escapeRegex = (s) => String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

function highlight(text, tokens) {
  const escaped = escapeHTML(text || '');
  if (tokens.length === 0) return escaped;
  const re = new RegExp(`(${tokens.map(escapeRegex).join('|')})`, 'gi');
  return escaped.replace(re, '<mark>$1</mark>');
}

export function palette() {
  return {
    open: false,
    query: '',
    hits: [],
    selected: 0,
    ready: false,
    empty: 'Type to search · tag:foo to filter',

    init() {
      this._token = 0;
      this._load = null;

      document.addEventListener('keydown', (event) => {
        const key = event.key || '';
        const typing = ['INPUT', 'TEXTAREA', 'SELECT'].includes(
          (event.target && event.target.tagName) || '',
        );
        if ((event.metaKey || event.ctrlKey) && key.toLowerCase() === 'k') {
          event.preventDefault();
          this.show();
        } else if (key === '/' && !typing && !event.metaKey && !event.ctrlKey) {
          event.preventDefault();
          this.show();
        } else if (key === 'Escape') {
          this.hide();
        }
      });

      document.querySelectorAll('[data-search-open]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.preventDefault();
          this.show();
        });
      });

      // Warm the index so the first ⌘K is instant.
      const warm = () => this.load();
      if ('requestIdleCallback' in window) requestIdleCallback(warm);
      else setTimeout(warm, 1500);
    },

    show() {
      this.open = true;
      this.query = '';
      this.hits = [];
      this.selected = 0;
      this.empty = 'Type to search · tag:foo to filter';
      this.$nextTick(() => this.$refs.input && this.$refs.input.focus());
    },

    hide() {
      this.open = false;
    },

    load() {
      if (this._load) return this._load;
      this._load = fetch('/search-index.json')
        .then((r) => r.json())
        .then((payload) => {
          const docs = payload.docs || [];
          const byId = new Map(docs.map((d) => [d.id, d]));
          const index = new Document({ tokenize: 'forward', document: { id: 'id', index: FIELDS } });
          docs.forEach((d) => index.add(d));
          this.ready = true;
          return { index, byId, docs };
        })
        .catch(() => {
          this.empty = 'Search index unavailable';
          return { index: null, byId: new Map(), docs: [] };
        });
      return this._load;
    },

    async search() {
      const parsed = parse(this.query);
      const mine = ++this._token;

      if (!parsed.text && parsed.tags.length === 0) {
        this.hits = [];
        this.empty = 'Type to search · tag:foo to filter';
        return;
      }

      const { index, byId, docs } = await this.load();
      if (mine !== this._token) return;

      let hits = [];

      if (!parsed.text) {
        hits = docs
          .filter((d) => hasTag(d, parsed.tags))
          .slice(0, 20)
          .map((d) => ({ doc: d, snippet: d.summary || (d.body || '').slice(0, 140) }));
      } else if (index) {
        const results = await index.searchAsync(parsed.text, { limit: 20, enrich: false });
        if (mine !== this._token) return;
        const scores = new Map();
        for (const fieldResult of results || []) {
          const weight = WEIGHTS[fieldResult.field] || 1;
          for (const id of fieldResult.result || []) {
            scores.set(String(id), (scores.get(String(id)) || 0) + weight);
          }
        }
        hits = [...scores.entries()]
          .map(([id, score]) => ({ doc: byId.get(id), score }))
          .filter((h) => h.doc && hasTag(h.doc, parsed.tags))
          .sort((a, b) => b.score - a.score)
          .slice(0, 12)
          .map((h) => ({ doc: h.doc, snippet: snippet(h.doc, parsed.text) }));
      }

      this.hits = hits;
      this.selected = 0;
      this.empty = `No results for “${this.query}”`;
    },

    move(delta) {
      if (this.hits.length === 0) return;
      this.selected = (this.selected + delta + this.hits.length) % this.hits.length;
      this.$nextTick(() => {
        const el = this.$refs.list && this.$refs.list.querySelector('.search-result--selected');
        if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest' });
      });
    },

    commit() {
      const hit = this.hits[this.selected];
      if (hit) window.location.assign(hit.doc.url);
    },

    tokens() {
      return parse(this.query).text.split(/\s+/).filter(Boolean);
    },

    titleHTML(doc) {
      return highlight(doc.title, this.tokens());
    },

    snippetHTML(hit) {
      return highlight(hit.snippet, this.tokens());
    },

    tags(doc) {
      return String(doc.tags || '').split('|').filter(Boolean).slice(0, 3);
    },
  };
}
