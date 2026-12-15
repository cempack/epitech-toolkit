<p align="center">
  <img src="site/assets/logo.png" width="104" alt="">
</p>

<h1 align="center">epitech-toolkit</h1>

<p align="center">
  Your Epitech setup in one command, on Arch Linux and Ubuntu.
</p>

<p align="center">
  <a href="https://epitech.elliotmoreau.fr"><img src="https://img.shields.io/badge/site-epitech.elliotmoreau.fr-4cc38a?style=flat" alt="Website"></a>
  <img src="https://img.shields.io/badge/Arch_Linux-1793D1?style=flat&logo=archlinux&logoColor=white" alt="Arch Linux">
  <img src="https://img.shields.io/badge/Ubuntu-24.04_|_26.04-E95420?style=flat&logo=ubuntu&logoColor=white" alt="Ubuntu 24.04 and 26.04">
  <img src="https://img.shields.io/badge/Go-00ADD8?style=flat&logo=go&logoColor=white" alt="Go">
  <a href="https://github.com/cempack/epi/releases/latest"><img src="https://img.shields.io/github/v/release/cempack/epi?style=flat&label=epi&color=4cc38a" alt="epi release"></a>
  <a href="https://github.com/cempack/epitech.nvim"><img src="https://img.shields.io/badge/epitech.nvim-57A143?style=flat&logo=neovim&logoColor=white" alt="epitech.nvim"></a>
  <img src="https://img.shields.io/github/last-commit/cempack/epitech-toolkit?style=flat" alt="Last commit">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/cempack/epitech-toolkit?style=flat" alt="MIT license"></a>
</p>

<p align="center">
  <img src="site/assets/predeliver.png" width="760" alt="epitech predeliver on a my_ls project, flagging an untracked source file, a committed .o, a prototype in a .c and an unauthorized printf, with the tests passing at 100% coverage">
</p>

Everything the school's `dump.sh` installs, plus Neovim and VS Code set up for
the coding style, tools that check your project before the moulinette does, and
[`epi`](https://github.com/cempack/epi) to keep your Epitech folder organized.
It updates itself every week.

## Install

```sh
bash <(curl -fsSL https://raw.githubusercontent.com/cempack/epitech-toolkit/main/install.sh)
```

Run it as your user (it asks for sudo when it needs it), open a new terminal,
then check that everything works:

```sh
epitech doctor
```

## What you get

| | |
|---|---|
| **School tools** | `epiclang` with Banana, `banana-check-repo`, Criterion, CSFML, `tcsh`, Teams |
| **Editors** | Neovim with LazyVim and [epitech.nvim](https://github.com/cempack/epitech.nvim), the Epitech extension for VS Code (and [for Zed](https://github.com/cempack/epitech.nvim/blob/main/docs/zed.md)), the Epitech Vim and Emacs configs |
| **Development** | gcc, clang 21, gdb, valgrind, gcovr, make, lazygit, gh, ripgrep, fd, `mbake` |
| **Commands** | `epitech` (`predeliver`, `mem`, `doctor`, `upgrade`, `work`), `epi` |

## Commands

One binary, `epitech`, in `~/.local/bin`: every tool is `epitech <command>`.
The `epitech-predeliver`, `epitech-mem`, `epitech-doctor` and `epitech-upgrade`
commands of older installs are removed by the next upgrade.

| | |
|---|---|
| `epitech predeliver` | Clones what you **committed** and checks it like the moulinette: build on a fresh clone, relink, `clean`/`fclean`/`re`, Banana, authorized functions, `make tests_run`. Exits 1 when something blocks the delivery. |
| `epitech mem ./my_ls -l src` | Valgrind's report in plain words: each error and leak with the line of **your** code that caused it. `--asan` rebuilds with the sanitizers instead. Exits 1 on any problem. |
| `epitech doctor` | Tests that things work (a Criterion test compiles and runs, Banana reports, the plugin loads) and gives the command that fixes each problem. |
| `epi` | Clones your projects into `tek1/<module>/<name>`, names them from their subject and files the subject PDFs. [More](https://github.com/cempack/epi). |
| `epitech upgrade` | Updates everything now. A weekly timer runs it for you. |
| `epitech work` | A study session: a pomodoro, your daily goal, the project's subject, editor and terminal opened (laid out on your screens with Hyprland), and `epitech work stats` for the week. On [Omarchy](https://omarchy.org) it also lives in the bar and the menu. |

On a terminal each command draws a live board: a panel per section, a
progress bar, and a summary card at the end. Piped, or with `--plain`, it
prints plain lines to grep. `epitech help <command>` lists the options;
`epitech upgrade --window` and `epitech doctor --window` open in a Ghostty
window of their own (for a menu entry or a keybinding).

<details>
<summary><b>What <code>epitech predeliver</code> checks</b></summary>

- **Repository:** uncommitted changes, `.c`/`.h` files never added to git,
  unpushed commits, tracked build products (`.o`, `vgcore.*`, `a.out`,
  `unit_tests`, binaries, `.vscode/`…), large files, `banana-check-repo`. A
  library no Makefile builds, like the `libshell.a` a subject hands out, is
  kept: the subject asks you to push it.
- **Build, on a fresh clone:** `make` works without your local leftovers, the
  binary named by `NAME` appears, a second `make` doesn't relink, `clean`,
  `fclean` and `re` do their job, compiler warnings.
- **Coding style:** Banana on every tracked file.
- **Authorized functions:** every function the binary calls, against the
  subject's list. `epi` reads it from the subject it filed: a list, a whole
  library (CSFML's `sf*`, the math library), or all the libC minus forbidden
  functions. `--allowed "malloc, free, write(2), sf*"` sets it yourself,
  remembered for the project; when the subject says otherwise, you're told.
  Calls the compiler writes itself (`printf("text\n")` becomes `puts`) are
  explained.
- **Unit tests:** `make tests_run` passes (what the moulinette runs), with
  coverage when gcovr is there.
- **Memory**, with `--run "ARGS"`: the program under valgrind.

`--no-tests` skips the tests, `--keep` keeps the clone to look at.
</details>

<details>
<summary><b>What <code>epitech work</code> does</b></summary>

`epitech work start` (or "Work mode" in your launcher, or on Omarchy the
bar's button and Super+Space → Work) picks the project you're in, opens its
subject PDF, your editor in a terminal and Gemini, and with Hyprland lays them
out on the screens plugged in now. By default, each 25-minute focus block ends
with a 5-minute break. Every fourth break lasts 15 minutes. The timer pauses
when you step away and counts focus time towards the day's goal.

| | |
|---|---|
| `epitech work` | where you are: the phase, today, the week |
| `epitech work start [project]` | start, or switch project; `--no-layout` for just the timer |
| `epitech work toggle` | start, pause, resume, or end a break early |
| `epitech work stop` / `skip` | end the session / end this block now |
| `epitech work layout [-n]` | lay the windows out again (`-n` shows the plan) |
| `epitech work stats [--window]` | days, weeks, projects; space starts or pauses |
| `epitech work menu` | these in fuzzel, wofi, rofi, bemenu or dmenu: bind it to a key |
| `epitech work status --waybar` | for a Waybar custom module; `--line` for tmux or polybar, `--follow` to keep printing |

On Omarchy the bar plugin keeps time, shows the break screen and pauses the
clock when you're away. Anywhere else a small `epitech work driver` starts
with the session and does the same: a full-screen terminal at each break
(`"break_screen": false` turns it off) and the idle pause through GNOME, KDE,
`swayidle` (Hyprland, Sway, niri…) or `xprintidle` on X11. Its terminal is the
first of yours it knows: `$TERMINAL`, then Ghostty, kitty, foot, Alacritty,
WezTerm, Konsole, Ptyxis, GNOME Terminal, Console, Xfce Terminal, xterm.

Goals per weekday, block lengths, the idle pause (`idle_pause`, 0 for none)
and the apps it opens are in `~/.config/epitech/work.json`. `epitech install`
sets it up: on Omarchy the bar plugin and the menu entries, elsewhere a "Work
mode" launcher entry with Start/Pause, Skip and Stop as its actions. `epitech
work install` does just that and `epitech work uninstall` removes it, keeping
your history.

```jsonc
// Waybar
"custom/work": { "exec": "epitech work status --waybar --follow", "return-type": "json",
                 "on-click": "epitech work toggle", "on-click-right": "epitech work menu" }
```
</details>

<details>
<summary><b>What <code>epitech mem</code> prints</b></summary>

```
 MEMORY ERRORS
  ✗ reads 1 byte outside valid memory  (0 bytes after a block of size 8 alloc'd)
      at display.c:42 in print_name
           42 │ while (name[i] != '\0') {
      block allocated at parse.c:18 in add_entry
           18 │ entry->name = malloc(sizeof(char) * len);

 LEAKS
  ✗ 64 bytes in 2 blocks definitely lost
      allocated at parse.c:18 in add_entry

 FILES LEFT OPEN
  ! file descriptor 3 (src) never closed
      opened at list.c:12 in read_dir
```

A crash gets its own section with the line that crashed. "Possibly lost"
blocks and open files count as things to look at in the verdict. `--full`
adds valgrind's whole report.
</details>

## Editors

**Neovim.** [LazyVim](https://www.lazyvim.org/) with
[epitech.nvim](https://github.com/cempack/epitech.nvim): format on save that
passes Banana, Banana's reports as you save, function length and nesting meters,
one-key fixes, project scaffolding, `make` and Criterion in the quickfix list, and
hidden files shown in the file explorer and pickers. The
installer is careful with your config: no config gets the LazyVim starter, a
LazyVim config only gets `lua/plugins/epitech-dump-arch.lua`, any other config is
left alone.

**VS Code.** When `code`, `codium` or `code-oss` is installed, the
[Epitech extension](https://github.com/cempack/epitech.nvim/tree/main/vscode)
brings the same formatter, Banana's reports in the Problems panel, the meters and
**Epitech: New Project**. Installed VS Code later? Run `epitech upgrade`.

## Arch or Ubuntu

The same command installs the same things; only where they come from differs.

| | Arch | Ubuntu |
|---|---|---|
| School packages | pacman and the AUR (Teams) | Epitech's PPA: `epitech-cpool` brings Banana, Criterion, CSFML, valgrind, tcsh… |
| epiclang and Banana | Epitech's PPA, unpacked into `~/.local` | apt, from the PPA |
| Neovim 0.11+ | pacman | the official release in `~/.local` (24.04 ships 0.9) |
| clang-format 21+ | pacman | `uv tool` in `~/.local/bin` |
| lazygit, Teams | pacman, the AUR | apt when it has them, else their GitHub releases |

On an Ubuntu release the PPA doesn't cover, Ubuntu's Criterion and CSFML are
used, and epiclang and Banana go into `~/.local` as on Arch.

## Updates

A weekly timer runs `epitech upgrade`: epiclang and Banana, the Emacs and Vim
configs, epitech.nvim (never your other plugins), the VS Code extension, `epi`,
`epitech` itself and work mode's bar plugin or launcher entry. `epitech upgrade --check` only reports, and takes about
half a second: the steps run side by side, and nothing is downloaded to find
out whether it changed. When the timer's run fails, a notification says so.

Every download is checked before it's installed: the PPA's packages against
Launchpad's SHA-256, `epi` and `epitech` against their release's `SHA256SUMS`,
the others against the digest GitHub publishes. A new version is written next
to the old one, run, then renamed over it; if it doesn't work, the old one
stays. The last three versions of epiclang and Banana are kept in
`~/.local/share/epitech-upgrade/backups`.

System packages stay the package manager's (`yay -Syu`, `sudo apt upgrade`): the
updater never uses sudo, it tells you what to install when the installer adds
something new.

<details>
<summary><b>Install options</b></summary>

```sh
git clone https://github.com/cempack/epitech-toolkit.git
cd epitech-toolkit
./install.sh            # everything
./install.sh --no-sys   # no package manager or sudo: user-space parts only
```

Re-running is safe. With `--no-sys`, the editors and tools (including
`clang-format` 21+) must already be installed.
</details>

<details>
<summary><b>Uninstall</b></summary>

First, while epitech.nvim is still installed, run `:EpitechHooks remove` in the
repositories where you added its pre-push hook, and `:EpitechLazygit remove` if
you added its lazygit key. Then:

```sh
systemctl --user disable --now epitech-upgrade.timer
epitech work uninstall
rm ~/.config/systemd/user/epitech-upgrade.{service,timer}
rm ~/.local/bin/{epitech,epitech-emacs,epi}
rm ~/.local/bin/{epiclang,epiclang.py,banana-check-repo,teams-for-linux}
rm ~/.config/nvim/lua/plugins/epitech-dump-arch.lua
code --uninstall-extension cempack.epitech   # or codium / code-oss
rm -rf ~/.local/share/nvim/lazy/epitech.nvim ~/.local/share/nvim/epitech.nvim
rm -rf ~/.local/lib/epiclang ~/.local/share/epitech-upgrade ~/.local/share/epitech-dump-arch
```

On Ubuntu, also `rm -rf ~/.local/share/epitech-dump-arch/nvim ~/.local/bin/nvim`
and `uv tool uninstall clang-format` if the installer added them. Optionally
remove the packages (`sudo pacman -Rns`, `sudo apt remove`), the Epitech blocks
from `~/.emacs`, `~/.vimrc`, `~/.vim/epitech.vim` and
`~/.emacs.d/lisp/{epitech,site-start.d}`, and the `epi` line from `~/.bashrc`
(and `~/.zshrc`). The LazyVim starter stays: it may hold your own changes.
</details>

## Development

`epitech` is Go (`cmd/epitech`, `internal/`); `go test ./...` runs its unit
and integration tests, which fake GitHub and Launchpad and never touch your
home. `test/run` runs everything: the bash installer's tests, the Go tests,
then the commands on real projects (set
`EPITECH_NVIM_DIR` to test against a local epitech.nvim checkout). Each push to
`main` that changes the Go code is tested and published as the release
`toolkit-v0.N`, which installs and `epitech upgrade` download. Work mode is
`internal/work` (the timer, the stats, the window layout, and without
Omarchy the driver, the break screen and the launchers) and
[`work/`](work): the Omarchy plugin, its menu block and
[`CONTRACT.md`](work/CONTRACT.md) between the two; `node --test
work/dev/model.test.js` tests the plugin's model and `work/dev/preview.sh`
renders its card and break screen. `install.sh`
stays a small bash bootstrap: sudo and the packages, the binary, then
`epitech install`. `lib/tools.sh` is also the bridge for installs from before
the binary: their weekly bash `epitech-upgrade` downloads this repository and
calls it, and it installs the binary and hands over (`test/upgrade-old`). The website is in [`site/`](site) and deploys on push.

Formerly `epitech-dump-arch`: the old address redirects. Files on disk keep that
name (`~/.local/share/epitech-dump-arch`, the LazyVim spec and its `Managed by`
line) so existing installs keep working.

<sub>Unofficial, not affiliated with Epitech. MIT license.</sub>
