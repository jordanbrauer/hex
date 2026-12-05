// Random-entry shuffle: any anchor carrying `data-random-entry` navigates to
// a random page from /search-index.json. Progressive — the anchor's href is a
// real page (the A–Z index) without JS, and a failed fetch leaves the reader
// where they are instead of surfacing an error.

const INDEX = '/search-index.json';

// pickEntry chooses one page URL from the search-index documents. Returns
// null when the payload has nothing navigable, so callers can no-op.
export function pickEntry(docs) {
  const urls = (Array.isArray(docs) ? docs : [])
    .map((doc) => (doc && typeof doc.url === 'string' ? doc.url : ''))
    .filter(Boolean);
  if (urls.length === 0) return null;
  return urls[Math.floor(Math.random() * urls.length)];
}

// loader fetches the index once; a failed request resets the cache so the
// next click retries rather than staying broken for the rest of the visit.
function loader() {
  let pending = null;

  return function load() {
    if (!pending) {
      pending = fetch(INDEX)
        .then((res) => (res.ok ? res.json() : Promise.reject(new Error('index unavailable'))))
        .then((payload) => (payload && Array.isArray(payload.docs) ? payload.docs : []))
        .catch(() => {
          pending = null;
          return [];
        });
    }
    return pending;
  };
}

export function randomEntry() {
  const links = document.querySelectorAll('[data-random-entry]');
  if (links.length === 0) return;

  const load = loader();

  links.forEach((link) => {
    link.addEventListener('click', async (event) => {
      event.preventDefault();
      const url = pickEntry(await load());
      if (url) window.location.assign(url);
    });
  });
}
