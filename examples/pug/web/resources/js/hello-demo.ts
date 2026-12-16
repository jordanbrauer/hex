export class HelloDemo {
  count = 0;
  open = true;

  increment(): void {
    this.count += 1;
  }

  toggle(): void {
    this.open = !this.open;
  }
}
