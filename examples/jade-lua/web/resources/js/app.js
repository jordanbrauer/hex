// Vite entry: bundle Alpine + htmx and the example stylesheet into dist/web.
// Pug templates drive Alpine state with x-data/@click/x-text and fetch the
// server-rendered component templates through htmx hx-get attributes.
import "../css/app.css";
import Alpine from "alpinejs";
import htmx from "htmx.org";

window.Alpine = Alpine;
window.htmx = htmx;

Alpine.start();
