// hex/site client entrypoint.
//
// Alpine components (palette, theme) + htmx (search fragments) + FlexSearch
// (instant local search) bundled by esbuild; Tailwind owns the CSS build.
// Everything here is progressive: pages work without JS, the palette and
// widgets are enhancements.

import Alpine from 'alpinejs';
import htmx from 'htmx.org';
import { palette } from './palette.js';
import { randomEntry } from './random.js';
import { theme } from './theme.js';
import { codeCopy, tocActive } from './widgets.js';

window.Alpine = Alpine;
window.htmx = htmx;

Alpine.data('palette', palette);
Alpine.data('theme', theme);
Alpine.start();

function initWidgets() {
  codeCopy();
  tocActive();
  randomEntry();
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', initWidgets);
} else {
  initWidgets();
}
