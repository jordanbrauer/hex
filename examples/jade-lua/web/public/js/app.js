const slots = document.querySelectorAll("[data-component-src]");

for (const slot of slots) {
  fetch(slot.dataset.componentSrc)
    .then((res) => {
      if (!res.ok) throw new Error(`component request failed: ${res.status}`);
      return res.text();
    })
    .then((html) => {
      slot.innerHTML = html;
    })
    .catch((err) => {
      slot.textContent = err.message;
      slot.classList.add("component-error");
    });
}
