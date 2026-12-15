# Epitech Toolkit reference

[Quick start](../README.md) · [Commands](#commands) · [Work mode](#work-mode) · [Editors](#editors) · [Updates](#updates) · [Uninstall](#uninstall) · [Development](#development)

## Install options

Run the [installer](../install.sh) in Bash as your regular user. It requests
`sudo` for system packages and refuses to run as root. Rerun it to refresh integrations.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/cempack/epitech-toolkit/main/install.sh)
```

To inspect the code first, clone the repository.

```bash
git clone https://github.com/cempack/epitech-toolkit.git
cd epitech-toolkit
./install.sh
```

For a user-only install, run `./install.sh --no-sys` after installing the
system dependencies yourself. This skips the package manager and `sudo`.
The installer can still add user tools to `~/.local`.

Run `epitech doctor` in a new terminal. If the command is missing, add
`~/.local/bin` to your `PATH`.

## Packages

| Group | Tools |
| --- | --- |
| Epitech | `epiclang`, Banana, `banana-check-repo`, Criterion, CSFML, `tcsh`, Teams |
| Editors | Neovim with LazyVim and [epitech.nvim](https://github.com/cempack/epitech.nvim), VS Code extension, Vim and Emacs configs |
| Build and debug | GCC, Clang, clang-format 21+, GDB, Valgrind, gcovr, Make, `mbake` |
| Navigation and Git | ripgrep, `fd`, lazygit, `gh`, [`epi`](https://github.com/cempack/epi) |

## Arch or Ubuntu

[System package lists](../lib/system.sh) cover Arch Linux and Ubuntu 24.04 and 26.04.

| Tool | Arch Linux | Ubuntu |
| --- | --- | --- |
| School packages | pacman | `epitech-cpool` from Epitech's PPA |
| epiclang and Banana | PPA packages unpacked into `~/.local` | apt via Epitech's PPA |
| Neovim 0.11.2+ | pacman | Official release in `~/.local` if missing or too old |
| clang-format 21+ | pacman | `uv tool` if missing or too old |
| lazygit | pacman | GitHub release if missing |
| Teams | AUR | GitHub release installed with apt |

If the PPA lacks packages for your Ubuntu release, the installer uses
Ubuntu's Criterion and CSFML packages. It installs epiclang and Banana
under `~/.local` as on Arch.

## Commands

Run `epitech help <command>` for options and `epitech version` for the
installed version.

| Command | Result |
| --- | --- |
| `epitech predeliver` | [Check a fresh clone](#submission-checks) of the last commit. |
| `epitech mem ./my_ls -l src` | [Trace memory errors](#memory-checks) to your source files. |
| `epitech work start` | Start a [focus session](#work-mode) in this project. |
| `epi` | Clone projects into `tek1/<module>/<name>` and file the subject PDFs. |
| `epitech doctor` | Check Criterion, CSFML, Banana, and your editor. Get fixes for failed checks. |
| `epitech upgrade` | Apply [updates](#updates) now. |
| `epitech install` | Set up user commands, the weekly timer, and work mode. Add `--no-upgrade` to skip the forced upgrade. |

- Pipe the checks or updater output, or add `--plain`, for plain text.
- Use `epitech doctor --window` or `epitech upgrade --window` for a floating Ghostty window.
- `epitech doctor --quick` skips Criterion and CSFML builds and Neovim startup.
  A failed required check returns status 1.

## Submission checks

`epitech predeliver [project]` inspects the working tree, then builds and
tests **what you committed** in a temporary clone. A blocking problem
returns exit status 1.

| Check | What the report covers |
| --- | --- |
| Repository | Uncommitted changes, untracked C files and headers, unpushed commits, large files, and `banana-check-repo` results |
| Tracked files | Build products and temporary files such as `.o`, `vgcore.*`, `a.out`, `unit_tests`, binaries, and `.vscode/` |
| Build | Compiler warnings, the binary named by `NAME`, unnecessary relinking, and the `clean`, `fclean`, and `re` targets |
| Style | Banana diagnostics for tracked files |
| Functions | Calls in the binary compared with the subject's allowed functions |
| Tests | `make tests_run` and coverage when gcovr is available |

Libraries supplied by the subject, such as `libshell.a`, pass if no Makefile
builds them. The report explains compiler substitutions like
`printf("text\n")` becoming `puts`.

`epi` reads allowed functions, entire libraries such as CSFML or libm, and
libc exclusions from the subject PDF. A conflicting saved list triggers a warning.

| Option | Effect |
| --- | --- |
| `--allowed "malloc, free, write(2), sf*"` | Save an explicit list for this project. |
| `--forget-allowed` | Clear the saved list. |
| `--run "ARGS"` | Also run the program under Valgrind with these arguments. |
| `--no-tests` | Skip unit tests. |
| `--keep` | Keep the clone and print its path. |

## Memory checks

`epitech mem [--asan] [--full] [--plain] [--] PROGRAM [ARGS...]` keeps
the terminal available to interactive programs. A bare name like `my_ls`
runs `./my_ls`.

Valgrind checks invalid reads and writes, uninitialized values, bad frees,
leaks, and open files. The report pairs each error with its allocation site
when available.

```text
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

Crashes have a separate section. Review open files and blocks marked
"possibly lost". Memory problems return status 1. Otherwise the command
returns the program's exit status.

- `--full` includes the complete Valgrind or sanitizer report.
- `--asan` runs `make re` with AddressSanitizer and UndefinedBehaviorSanitizer.
  It leaves the Makefile unchanged and runs `make fclean` afterward.

## Work mode

`epitech work start` opens the current project's subject PDF, your editor
in a terminal, and Gemini. Hyprland arranges the windows across your
screens. Use `epitech work start --no-layout` for the timer alone.

| Command | Action |
| --- | --- |
| `epitech work` | Show the current phase and daily and weekly totals. |
| `epitech work start [project]` | Start or switch projects. Use `--subject bootstrap` to choose another PDF. |
| `epitech work toggle` | Start, pause, resume, or end a break early. |
| `epitech work skip` | End the current block. |
| `epitech work stop` | End the session. |
| `epitech work layout` | Rearrange windows on Hyprland. Add `-n` to preview the layout. |
| `epitech work stats` | Browse days, weeks, and projects. Space starts or pauses the timer. Add `--window` for a new terminal. |
| `epitech work menu` | Pick an action in fuzzel, wofi, rofi, bemenu, or dmenu. |
| `epitech work status` | Use `--json` for state, `--waybar` for Waybar, or `--line` for tmux or Polybar. Add `--follow` to either bar format for continuous output. |

### Timer settings

By default, focus for 25 minutes and break for 5. Every fourth break
lasts 15 minutes. Only active focus counts toward your daily goal.

Override the [defaults](../internal/work/config.go) in
`~/.config/epitech/work.json`. All fields are optional.

```json
{
  "pomodoro": {
    "focus": 25,
    "break": 5,
    "long_break": 15,
    "long_every": 4,
    "auto_resume": true
  },
  "idle_pause": 300,
  "break_screen": true
}
```

- `goals` maps `mon` through `sun` to hours. The default is four hours
  each weekday and zero on weekends.
- `idle_pause` counts seconds without input. Set it to `0` to disable
  idle detection or to at least `30` to change the delay.
- `apps` controls `gemini`, `pdf`, `spotify`, and `browser`.
  The default Gemini prompt lives in `~/.config/epitech/gemini-prompt.md`.

### Desktop integration

`epitech work install` restores the desktop integration.
`epitech work uninstall` removes it and keeps your history and settings.

On [Omarchy](https://omarchy.org), use the bar button or **Super+Space**
then **Work**. The plugin handles breaks and idle detection.

Elsewhere, the **Work mode** launcher offers **Start/Pause**, **Skip**,
and **Stop**. The session runs `epitech work driver` to detect idle time via
GNOME, KDE, `swayidle`, or `xprintidle`. Set `break_screen` to `false` to
disable the driver's full-screen break terminal.

Work mode tries a supported `$TERMINAL` first, then Ghostty, kitty, foot,
Alacritty, WezTerm, Konsole, Ptyxis, GNOME Terminal, Console, Xfce Terminal,
and xterm.

For Waybar, add this module to your configuration.

```json
{
  "custom/work": {
    "exec": "epitech work status --waybar --follow",
    "return-type": "json",
    "on-click": "epitech work toggle",
    "on-click-right": "epitech work menu"
  }
}
```

## Editors

[epitech.nvim](https://github.com/cempack/epitech.nvim) adds formatting,
Banana diagnostics on save, function length and nesting meters, quick
fixes, and project templates. Neovim shows Make and Criterion results in
the quickfix list and hidden files in the explorer and pickers.

| Existing Neovim setup | Installer behavior |
| --- | --- |
| Empty or missing config | Install the [LazyVim](https://www.lazyvim.org/) starter and plugin spec. |
| LazyVim | Manage only `lua/plugins/epitech-dump-arch.lua`. |
| Other config | Leave it unchanged. |

For VS Code, VSCodium, or Code OSS, the [extension](https://github.com/cempack/epitech.nvim/tree/main/vscode)
adds the formatter, meters, Banana reports in **Problems**, and
**Epitech: New Project**. If you install the editor later, run
`epitech upgrade`. For Zed, follow the [Zed setup guide](https://github.com/cempack/epitech.nvim/blob/main/docs/zed.md).

## Updates

A [weekly user timer](../systemd/epitech-upgrade.timer) runs
`epitech upgrade`. A notification reports failures.

| Command | Action |
| --- | --- |
| `epitech upgrade --check` | Report pending changes without applying them. |
| `epitech upgrade` | Update the tools now. |
| `epitech upgrade --force` | Reinstall managed tools even when current. |

- **Managed tools** include local copies of epiclang, Banana, and Neovim,
  Vim and Emacs configs, epitech.nvim, the VS Code extension, `epi`, `epitech`,
  and work mode. Other Neovim plugins stay unchanged.
- **Verification** uses Launchpad SHA-256 hashes for PPA packages,
  release `SHA256SUMS` for `epi` and `epitech`, and GitHub digests for other releases.
  Failed validation leaves existing files intact.
- **Backups** of the last three epiclang and Banana versions live in
  `~/.local/share/epitech-upgrade/backups`.
- **System packages** still use `yay -Syu` or `sudo apt upgrade`. The updater
  reports missing packages and runs without `sudo`.

### Older installations

The former `epitech-dump-arch` address redirects here. The checkout at
`~/.local/share/epitech-dump-arch`, LazyVim spec, and `Managed by` marker
retain that name.

The old weekly script installs the binary via [lib/tools.sh](../lib/tools.sh).
Migration removes `epitech-predeliver`, `epitech-mem`, `epitech-doctor`,
and `epitech-upgrade`. Update shortcuts to use `epitech <command>`.

## Uninstall

Back up local changes first. Check each path below and skip files you
installed yourself. These examples assume the default directories.

1. Before removing epitech.nvim, run `:EpitechHooks remove` in each
   repository where you enabled its pre-push hook. Run
   `:EpitechLazygit remove` if you added its lazygit key.
2. Disable the timer and remove the desktop integration while the binary
   is still installed.

   ```bash
   systemctl --user disable --now epitech-upgrade.timer
   epitech work uninstall
   ```

3. Remove the toolkit's files. For the VS Code extension, substitute
   `codium` or `code-oss` if needed.

   ```bash
   rm ~/.config/systemd/user/epitech-upgrade.{service,timer}
   systemctl --user daemon-reload
   rm ~/.local/bin/{epitech,epitech-emacs,epi}
   rm ~/.local/bin/{epiclang,epiclang.py,banana-check-repo,teams-for-linux}
   rm ~/.config/nvim/lua/plugins/epitech-dump-arch.lua
   code --uninstall-extension cempack.epitech
   rm -rf ~/.local/share/nvim/lazy/epitech.nvim ~/.local/share/nvim/epitech.nvim
   rm -rf ~/.local/lib/epiclang ~/.local/share/epitech-upgrade ~/.local/share/epitech-dump-arch
   ```

If the installer added a local Neovim, remove the `~/.local/bin/nvim`
symlink to the deleted copy. If it installed clang-format through uv,
run `uv tool uninstall clang-format`.

Remove unneeded packages with `sudo pacman -Rns` or `sudo apt remove`.
Remove the toolkit's entries in `~/.emacs`, `~/.vimrc`, `~/.vim/epitech.vim`,
and `~/.emacs.d/lisp/{epitech,site-start.d}`. Remove the `epi shell` line
from `~/.bashrc` and `~/.zshrc`. Keep your LazyVim starter if you customized it.

## Development

Run these commands at the repository root.

| Command | Coverage |
| --- | --- |
| `go test ./...` | Unit and integration tests with isolated homes and simulated GitHub and Launchpad responses |
| `test/run` | Installer and migration tests, Go checks, command tests on projects, and plugin model tests when Node is available |
| `node --test work/dev/model.test.js` | Omarchy bar and card logic |
| `work/dev/preview.sh` | Preview the card and break screen |

For the Neovim Lua tests, set `EPITECH_NVIM_DIR` to the local epitech.nvim
checkout and `EPITECH_DUMP_ARCH_REPO` to this repository.

- [cmd/epitech](../cmd/epitech) and [internal](../internal) implement the Go CLI.
  The Bash installer handles system packages and the binary, then runs `epitech install`.
- [internal/work](../internal/work) owns the timer, stats, layouts, driver,
  break screen, and launcher. [work](../work) contains the Omarchy plugin,
  menu integration, and [plugin contract](../work/CONTRACT.md).
- The [release workflow](../.github/workflows/release.yml) tests changes to
  Go and related files on `main` and publishes `toolkit-v0.N` for installs and upgrades.
- The [website](../site) deploys on pushes to `main`.
