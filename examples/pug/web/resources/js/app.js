import "../css/app.css";
import Alpine from "alpinejs";
import htmx from "htmx.org";

Alpine.data("helloDemo", () => ({
  count: 0,
  open: true,
  increment() {
    this.count += 1;
  },
  toggle() {
    this.open = !this.open;
  },
}));

window.Alpine = Alpine;
window.htmx = htmx;

Alpine.start();
