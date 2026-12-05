// Light / dark / system theme toggle. Persisted under `wiki-theme`; the
// inline head script in the theme's header applies it before first paint.

const KEY = 'wiki-theme';

function apply(theme) {
  const root = document.documentElement;
  if (theme === 'light' || theme === 'dark') root.setAttribute('data-theme', theme);
  else root.removeAttribute('data-theme');
}

function stored() {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

export function theme() {
  return {
    current: stored(),

    init() {
      apply(this.current);
    },

    get icon() {
      if (this.current === 'dark') return '☾';
      if (this.current === 'light') return '☀';
      return '◐';
    },

    cycle() {
      const order = [null, 'light', 'dark'];
      this.current = order[(order.indexOf(this.current) + 1) % order.length];
      try {
        if (this.current) localStorage.setItem(KEY, this.current);
        else localStorage.removeItem(KEY);
      } catch {
        /* storage unavailable: still toggle in-memory */
      }
      apply(this.current);
      document.querySelectorAll('[data-theme-toggle]').forEach((btn) => {
        btn.setAttribute('aria-label', `Theme: ${this.current || 'system'}`);
        btn.textContent = this.icon;
      });
    },
  };
}
