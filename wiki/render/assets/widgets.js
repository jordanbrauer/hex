// hex/wiki widgets: theme toggle, code-copy buttons, and TOC scroll-spy.
//
// Part of the wiki feature's built-in frontend (no build step, no deps).
// Each widget is opt-in through markup, so themes can drop any of them:
//
//   [data-theme-toggle]      buttons that cycle light → dark (persisted)
//   .content pre code        gets a copy button appended
//   nav[data-toc]            links to #ids highlight as headings scroll by
(function () {
  'use strict';

  // ---------------------------------------------------------------- theme

  var THEME_KEY = 'wiki-theme';

  function applyTheme(theme) {
    var root = document.documentElement;
    if (theme === 'light' || theme === 'dark') {
      root.setAttribute('data-theme', theme);
    } else {
      root.removeAttribute('data-theme');
    }
    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      btn.setAttribute('aria-label', 'Theme: ' + (theme || 'system'));
      btn.textContent = theme === 'dark' ? '☾' : theme === 'light' ? '☀' : '◐';
    });
  }

  function storedTheme() {
    try { return localStorage.getItem(THEME_KEY); } catch (e) { return null; }
  }

  function initTheme() {
    applyTheme(storedTheme());
    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var order = [null, 'light', 'dark'];
        var next = order[(order.indexOf(storedTheme()) + 1) % order.length];
        try {
          if (next) localStorage.setItem(THEME_KEY, next);
          else localStorage.removeItem(THEME_KEY);
        } catch (e) { /* storage unavailable: still toggle in-memory */ }
        applyTheme(next);
      });
    });
  }

  // ------------------------------------------------------------ code copy

  function initCodeCopy() {
    if (!navigator.clipboard) return;
    document.querySelectorAll('.content pre').forEach(function (pre) {
      var code = pre.querySelector('code');
      if (!code) return;
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'copy-btn';
      btn.textContent = 'copy';
      btn.setAttribute('aria-label', 'Copy code');
      btn.addEventListener('click', function () {
        navigator.clipboard.writeText(code.innerText).then(function () {
          btn.textContent = 'copied';
          setTimeout(function () { btn.textContent = 'copy'; }, 1500);
        });
      });
      pre.appendChild(btn);
    });
  }

  // ---------------------------------------------------------- toc scrollspy

  function initTOCActive() {
    var nav = document.querySelector('nav[data-toc]');
    if (!nav || !('IntersectionObserver' in window)) return;
    var links = nav.querySelectorAll('a[href^="#"]');
    if (!links.length) return;

    var byId = {};
    links.forEach(function (a) { byId[a.getAttribute('href').slice(1)] = a; });

    var visible = {};
    var observer = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        visible[entry.target.id] = entry.isIntersecting;
      });
      var current = null;
      Object.keys(byId).forEach(function (id) {
        if (visible[id] && !current) current = id;
      });
      links.forEach(function (a) { a.classList.remove('is-active'); });
      if (current && byId[current]) byId[current].classList.add('is-active');
    }, { rootMargin: '0px 0px -70% 0px' });

    Object.keys(byId).forEach(function (id) {
      var heading = document.getElementById(id);
      if (heading) observer.observe(heading);
    });
  }

  function init() {
    initTheme();
    initCodeCopy();
    initTOCActive();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
