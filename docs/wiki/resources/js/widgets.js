// Code-block copy buttons + TOC scroll-spy. Plain DOM modules — no state
// worth handing to Alpine.

export function codeCopy() {
  if (!navigator.clipboard) return;
  document.querySelectorAll('.content pre').forEach((pre) => {
    const code = pre.querySelector('code');
    if (!code) return;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'copy-btn';
    btn.textContent = 'copy';
    btn.setAttribute('aria-label', 'Copy code');
    btn.addEventListener('click', () => {
      navigator.clipboard.writeText(code.innerText).then(() => {
        btn.textContent = 'copied';
        setTimeout(() => (btn.textContent = 'copy'), 1500);
      });
    });
    pre.appendChild(btn);
  });
}

export function tocActive() {
  const nav = document.querySelector('nav[data-toc]');
  if (!nav || !('IntersectionObserver' in window)) return;
  const links = nav.querySelectorAll('a[href^="#"]');
  if (links.length === 0) return;

  const byId = new Map();
  links.forEach((a) => byId.set(a.getAttribute('href').slice(1), a));

  const visible = new Map();
  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((e) => visible.set(e.target.id, e.isIntersecting));
      let current = null;
      for (const id of byId.keys()) {
        if (visible.get(id) && !current) current = id;
      }
      links.forEach((a) => a.classList.remove('is-active'));
      if (current) byId.get(current).classList.add('is-active');
    },
    { rootMargin: '0px 0px -70% 0px' },
  );

  for (const id of byId.keys()) {
    const heading = document.getElementById(id);
    if (heading) observer.observe(heading);
  }
}
