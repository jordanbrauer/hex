import "../css/app.css";
import Alpine from "alpinejs";
import htmx from "htmx.org";

class HelloDemo {
  count = 0;
  open = true;

  increment(): void {
    this.count += 1;
  }

  toggle(): void {
    this.open = !this.open;
  }
}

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
