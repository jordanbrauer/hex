// API docs page: render the configured OpenAPI document with the site-owned
// Scalar bundle. The document URL comes from the page's data-spec-url (a local
// /api/openapi.* artifact or a configured remote URL); no CDN is required.

import { createApiReference } from '@scalar/api-reference';
import '@scalar/api-reference/style.css';

const mount = document.querySelector('[data-api-reference]');

if (mount && mount.dataset.specUrl) {
  createApiReference(mount, { url: mount.dataset.specUrl });
}
