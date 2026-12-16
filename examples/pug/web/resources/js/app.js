import "../css/app.css";
import Alpine from "alpinejs";
import htmx from "htmx.org";

class HelloDemo {
  count = 0;
  open = true;

  increment() {
    this.count += 1;
  }

  toggle() {
    this.open = !this.open;
  }
}

Alpine.data("helloDemo", () => new HelloDemo());

window.Alpine = Alpine;
window.htmx = htmx;

Alpine.start();
