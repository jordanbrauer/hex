document.addEventListener("DOMContentLoaded", () => {
  const button = document.querySelector('[data-action="ping"]');
  const result = document.getElementById("ping-result");
  if (!button || !result) return;
  button.addEventListener("click", async () => {
    const res = await fetch("/api/greeting");
    const data = await res.json();
    result.textContent = data.greeting;
  });
});
