const statusLine = document.querySelector(".status");
let latestCopy = 0;

for (const button of document.querySelectorAll(".copy[data-copy]")) {
  const command = document.getElementById(button.dataset.copy);
  const label = button.querySelector("span");
  let reset;

  function showCopied(copied) {
    button.toggleAttribute("data-copied", copied);
    if (label) label.textContent = copied ? "Copied" : "Copy";
  }

  button.hidden = false;
  button.addEventListener("click", async () => {
    const attempt = ++latestCopy;
    statusLine.textContent = "";
    statusLine.removeAttribute("data-manual");
    try {
      await navigator.clipboard.writeText(command.textContent);
    } catch {
      if (attempt !== latestCopy) return;
      showCopied(false);
      const range = document.createRange();
      range.selectNodeContents(command);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      statusLine.setAttribute("data-manual", "");
      statusLine.textContent = "Copy the selected command manually.";
      return;
    }
    if (attempt !== latestCopy) return;
    clearTimeout(reset);
    showCopied(true);
    statusLine.textContent = "Command copied.";
    reset = setTimeout(() => {
      showCopied(false);
      if (attempt === latestCopy) statusLine.textContent = "";
    }, 2000);
  });
}

const motion = matchMedia("(prefers-reduced-motion: no-preference)");
const examples = document.querySelectorAll("[data-example]");
const picker = document.querySelector("#editor select");

function selectExample() {
  for (const example of examples) {
    example.hidden = example.dataset.example !== picker.value;
  }
}

selectExample();
picker.hidden = false;
picker.addEventListener("change", selectExample);

function replay(terminal) {
  for (const animation of terminal.getAnimations({ subtree: true })) animation.cancel();
  if (!motion.matches) return;
  const command = terminal.querySelector(".prompt code");
  const lines = terminal.querySelectorAll(".output:not([hidden]) > div");
  command.animate([
    { clipPath: "inset(0 100% 0 0)" },
    { clipPath: "inset(0)" },
  ], { duration: 540, easing: `steps(${command.textContent.length})` });
  lines.forEach((line, i) => {
    line.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: 600 + i * 120, duration: 100, fill: "backwards",
    });
  });
}

const observer = new IntersectionObserver(entries => {
  for (const entry of entries) {
    if (!entry.isIntersecting) continue;
    observer.unobserve(entry.target);
    replay(entry.target);
  }
}, { threshold: .35 });

for (const terminal of document.querySelectorAll(".terminal")) {
  const button = terminal.querySelector(".replay");
  button.hidden = false;
  button.addEventListener("click", () => replay(terminal));
  observer.observe(terminal);
}
picker.addEventListener("change", () => replay(document.querySelector("#editor .terminal")));
