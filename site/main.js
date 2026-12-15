const installer = document.querySelector("#installer");
const copy = document.querySelector(".copy");
const copyLabel = copy.querySelector("span");
const statusLine = document.querySelector(".status");
let reset;

copy.hidden = false;
copy.addEventListener("click", async () => {
  clearTimeout(reset);
  try {
    await navigator.clipboard.writeText(installer.textContent);
    copyLabel.textContent = "Copied";
    statusLine.textContent = "Install command copied.";
  } catch {
    copyLabel.textContent = "Copy";
    const range = document.createRange();
    range.selectNodeContents(installer);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    statusLine.textContent = "Copy the selected command using your device's Copy action.";
  }
  reset = setTimeout(() => {
    copyLabel.textContent = "Copy";
    statusLine.textContent = "";
  }, 4000);
});

const dialog = document.querySelector("dialog");
if (dialog.showModal) {
  const full = dialog.querySelector("a");
  const image = dialog.querySelector("img");
  for (const link of document.querySelectorAll('a[href$=".webp"]')) {
    link.setAttribute("aria-haspopup", "dialog");
    link.addEventListener("click", (event) => {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      image.alt = link.querySelector("img")?.alt ?? link.textContent;
      image.src = full.href = link.href;
      dialog.showModal();
      dialog.scrollTo(0, 0);
    });
  }
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
}
