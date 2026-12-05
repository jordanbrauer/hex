// hex/wiki command palette (⌘K) + client-side search.
//
// Part of the wiki feature's built-in frontend: no build step, no imports at
// author time. FlexSearch (vendored, served as vendor/flexsearch.bundle.min.js)
// indexes /search-index.json lazily on first open; if the engine asset is
// missing the palette still works through a simple weighted substring scorer.
//
// Query syntax:
//
//	foo bar        full-text across all fields
//	tag:payroll    restrict to pages carrying the tag
//
// Keyboard: ⌘K / Ctrl-K (or "/") opens, Esc closes, ↑/↓ moves, Enter opens.
(function () {
  'use strict';

  var WEIGHTS = { title: 10, aliases: 6, summary: 5, tags: 4, infobox: 3, body: 1 };
  var FIELDS = ['title', 'aliases', 'summary', 'tags', 'infobox', 'body'];

  var state = {
    loaded: null, // Promise<{search, docs}>
    hits: [],
    selected: 0,
  };

  function $(sel, root) { return (root || document).querySelector(sel); }

  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function escapeRegex(s) { return String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }

  function parseQuery(raw) {
    var tags = [];
    var text = String(raw)
      .replace(/\btag:(\S+)/gi, function (_, t) { tags.push(t.toLowerCase()); return ' '; })
      .replace(/\s+/g, ' ')
      .trim();
    return { tags: tags, text: text };
  }

  function terms(raw) {
    var p = parseQuery(raw);
    return p.text ? p.text.split(/\s+/) : [];
  }

  function hasTag(doc, filters) {
    if (!filters.length) return true;
    var docTags = String(doc.tags || '').toLowerCase().split('|');
    return filters.every(function (needle) {
      return docTags.some(function (t) { return t.indexOf(needle) !== -1; });
    });
  }

  function snippet(doc, text) {
    var needle = String(text).toLowerCase();
    if (!needle) return doc.summary || '';
    if (doc.summary && doc.summary.toLowerCase().indexOf(needle) !== -1) return doc.summary;
    var body = doc.body || '';
    var at = body.toLowerCase().indexOf(needle);
    if (at === -1) return doc.summary || body.slice(0, 140);
    var start = Math.max(0, at - 40);
    var end = Math.min(body.length, at + needle.length + 80);
    return (start > 0 ? '…' : '') + body.slice(start, end) + (end < body.length ? '…' : '');
  }

  function highlight(text, tokens) {
    var out = escapeHTML(text || '');
    if (!tokens.length) return out;
    var re = new RegExp('(' + tokens.map(escapeRegex).join('|') + ')', 'gi');
    return out.replace(re, '<mark>$1</mark>');
  }

  // fallback scorer: weighted term frequency over the same fields
  function fallbackSearch(docs, parsed) {
    var tokens = parsed.text.toLowerCase().split(/\s+/).filter(Boolean);
    var scored = [];
    docs.forEach(function (doc) {
      if (!hasTag(doc, parsed.tags)) return;
      var score = 0;
      FIELDS.forEach(function (field) {
        var hay = String(doc[field] || '').toLowerCase();
        if (!hay) return;
        tokens.forEach(function (t) {
          var n = hay.split(t).length - 1;
          if (n > 0) score += (WEIGHTS[field] || 1) * Math.min(n, 5);
        });
      });
      if (score > 0 || (parsed.tags.length && !tokens.length)) {
        scored.push({ doc: doc, score: score || (WEIGHTS.tags || 4) });
      }
    });
    scored.sort(function (a, b) { return b.score - a.score; });
    return scored;
  }

  function load() {
    if (state.loaded) return state.loaded;
    state.loaded = Promise.all([
      fetch('/search-index.json').then(function (r) { return r.json(); }),
      Promise.resolve(window.FlexSearch || null),
    ]).then(function (res) {
      var docs = (res[0] && res[0].docs) || [];
      var Flex = res[1];
      var byId = {};
      docs.forEach(function (d) { byId[d.id] = d; });
      if (!Flex || !Flex.Document) return { engine: null, docs: docs, byId: byId };
      var index = new Flex.Document({ tokenize: 'forward', document: { id: 'id', index: FIELDS } });
      docs.forEach(function (d) { index.add(d); });
      return { engine: index, docs: docs, byId: byId };
    }).catch(function () {
      return { engine: null, docs: [], byId: {} };
    });
    return state.loaded;
  }

  function search(raw) {
    var parsed = parseQuery(raw);
    if (!parsed.text && !parsed.tags.length) return Promise.resolve([]);
    return load().then(function (data) {
      if (!parsed.text) {
        return data.docs
          .filter(function (d) { return hasTag(d, parsed.tags); })
          .slice(0, 20)
          .map(function (d) { return { doc: d, score: 1, snippet: d.summary || (d.body || '').slice(0, 140) }; });
      }
      if (!data.engine) return fallbackSearch(data.docs, parsed).slice(0, 12).map(function (h) {
        return { doc: h.doc, score: h.score, snippet: snippet(h.doc, parsed.text) };
      });
      return data.engine.searchAsync(parsed.text, { limit: 20, enrich: false }).then(function (results) {
        var scores = {};
        (results || []).forEach(function (fieldResult) {
          var w = WEIGHTS[fieldResult.field] || 1;
          (fieldResult.result || []).forEach(function (id) {
            scores[id] = (scores[id] || 0) + w;
          });
        });
        var hits = [];
        Object.keys(scores).forEach(function (id) {
          var doc = data.byId[id];
          if (!doc || !hasTag(doc, parsed.tags)) return;
          hits.push({ doc: doc, score: scores[id], snippet: snippet(doc, parsed.text) });
        });
        hits.sort(function (a, b) { return b.score - a.score; });
        return hits.slice(0, 12);
      });
    });
  }

  function palette() { return document.querySelector('[data-search-dialog]'); }

  function render(raw) {
    var root = palette();
    if (!root) return;
    var list = $('[data-search-results]', root);
    var empty = $('[data-search-empty]', root);
    var tokens = terms(raw);

    if (!String(raw).trim()) {
      list.innerHTML = '';
      empty.textContent = 'Type to search · tag:foo to filter';
      empty.removeAttribute('hidden');
      return;
    }
    if (!state.hits.length) {
      list.innerHTML = '';
      empty.textContent = 'No results for “' + raw + '”';
      empty.removeAttribute('hidden');
      return;
    }

    empty.setAttribute('hidden', '');
    list.innerHTML = state.hits.map(function (hit, i) {
      var tags = String(hit.doc.tags || '').split('|').filter(Boolean).slice(0, 3)
        .map(function (t) { return '<span class="search-result__tag">' + escapeHTML(t) + '</span>'; }).join('');
      return '<li><a href="' + escapeHTML(hit.doc.url) + '" class="search-result' +
        (i === state.selected ? ' search-result--selected' : '') + '" data-index="' + i + '">' +
        '<div class="search-result__title">' + highlight(hit.doc.title, tokens) + '</div>' +
        '<div class="search-result__snippet">' + highlight(hit.snippet, tokens) + '</div>' +
        (tags ? '<div class="search-result__tags">' + tags + '</div>' : '') +
        '</a></li>';
    }).join('');
  }

  var token = 0;

  function query(raw) {
    var mine = ++token;
    return search(raw).then(function (hits) {
      if (mine !== token) return;
      state.hits = hits;
      state.selected = 0;
      render(raw);
    });
  }

  function open() {
    var root = palette();
    if (!root) return;
    root.removeAttribute('hidden');
    var input = $('[data-search-input]', root);
    input.value = '';
    state.hits = [];
    state.selected = 0;
    render('');
    requestAnimationFrame(function () { input.focus(); });
  }

  function close() {
    var root = palette();
    if (root) root.setAttribute('hidden', '');
  }

  function move(delta) {
    if (!state.hits.length) return;
    state.selected = (state.selected + delta + state.hits.length) % state.hits.length;
    var links = palette().querySelectorAll('.search-result');
    for (var i = 0; i < links.length; i++) {
      links[i].classList.toggle('search-result--selected', i === state.selected);
      if (i === state.selected && links[i].scrollIntoView) links[i].scrollIntoView({ block: 'nearest' });
    }
  }

  function commit() {
    var hit = state.hits[state.selected];
    if (hit) window.location.assign(hit.doc.url);
  }

  function typingInField(el) {
    if (!el) return false;
    var tag = (el.tagName || '').toLowerCase();
    return tag === 'input' || tag === 'textarea' || tag === 'select' || el.isContentEditable;
  }

  function init() {
    var root = palette();

    document.addEventListener('keydown', function (event) {
      var key = event.key || '';
      if ((event.metaKey || event.ctrlKey) && key.toLowerCase() === 'k') {
        event.preventDefault();
        open();
        return;
      }
      if (key === '/' && !typingInField(event.target) && !event.metaKey && !event.ctrlKey) {
        event.preventDefault();
        open();
        return;
      }
      if (key === 'Escape') close();
    });

    document.querySelectorAll('[data-search-open]').forEach(function (btn) {
      btn.addEventListener('click', function (e) { e.preventDefault(); open(); });
    });

    if (!root) return;

    var input = $('[data-search-input]', root);

    root.addEventListener('click', function (event) { if (event.target === root) close(); });
    var panel = $('[data-search-panel]', root);
    if (panel) panel.addEventListener('mousedown', function (e) { e.stopPropagation(); });

    input.addEventListener('input', function () { query(input.value); });
    input.addEventListener('keydown', function (event) {
      if (event.key === 'ArrowDown') { event.preventDefault(); move(1); }
      else if (event.key === 'ArrowUp') { event.preventDefault(); move(-1); }
      else if (event.key === 'Enter') { event.preventDefault(); commit(); }
    });

    // Warm the index shortly after load so the first ⌘K is instant.
    if ('requestIdleCallback' in window) {
      requestIdleCallback(function () { load(); });
    } else {
      setTimeout(load, 1500);
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
