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

const transcript = document.querySelector(".transcript");
const replay = document.querySelector("#replay");
const motion = matchMedia("(prefers-reduced-motion: no-preference)");
if (motion.matches && "IntersectionObserver" in window) {
  const command = transcript.querySelector("code");
  const results = transcript.querySelectorAll("dl > div, :scope > .failure");

  function play() {
    observer.disconnect();
    for (const animation of transcript.getAnimations({ subtree: true })) animation.cancel();
    if (!motion.matches) return;
    command.animate([
      { width: "0", borderColor: "currentColor" },
      { width: command.scrollWidth + "px", borderColor: "currentColor" },
    ], { duration: 950, easing: `steps(${command.textContent.length})` });
    results.forEach((row, i) => {
      row.animate([{ opacity: 0 }, { opacity: 1 }], {
        delay: 1100 + i * 240, duration: 110, fill: "backwards",
      });
    });
  }

  const observer = new IntersectionObserver(([entry]) => {
    if (entry.isIntersecting) play();
  });
  observer.observe(transcript);
  replay.hidden = false;
  replay.addEventListener("click", play);
}
