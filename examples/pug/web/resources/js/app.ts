import "../css/app.css";
import Alpine from "alpinejs";
import htmx from "htmx.org";

import { HelloDemo } from "./hello-demo";

Alpine.data("helloDemo", () => new HelloDemo());

declare global {
  interface Window {
    Alpine: typeof Alpine;
    htmx: typeof htmx;
  }
}

window.Alpine = Alpine;
window.htmx = htmx;

Alpine.start();
