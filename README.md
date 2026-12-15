[![Epitech Toolkit](docs/banner.png)](https://epitech.elliotmoreau.fr)

Set up your C tools, see Banana warnings in your editor and check your last commit before the moulinette runs.

[Try the terminal demos](https://epitech.elliotmoreau.fr/#tools) · [Command reference](docs/reference.md) · [Editor setup](docs/reference.md#editors)

## Install

**Arch Linux** or **Ubuntu 24.04 / 26.04**. Run in Bash as your regular user.
The [installer](install.sh) asks for `sudo` when needed.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/cempack/epitech-toolkit/main/install.sh)
```

Open a new terminal and check your setup.

```bash
epitech doctor
```

## Before you push

Run `epitech predeliver` in your project. It checks the repository, then builds
and tests a fresh clone of your commit. In this example, the tests pass but
the subject forbids `printf`.

```console
$ epitech predeliver --plain
  ✓ my_ls is built
  ✓ Banana: nothing to report
  ✗ unauthorized functions: printf
    printf: src/main.c
  ✓ tests pass

✗ 1 problem to fix before delivering
```

## Everyday commands

| Run | What it does |
| --- | --- |
| [`epi`](https://github.com/cempack/epi) | Organize projects and subject PDFs by module. |
| [`epitech work start`](docs/reference.md#work-mode) | Open your editor and subject, then start a 25-minute focus block. |
| `make tests_run` | Run the project's Criterion tests. |
| [`epitech mem ./my_ls`](docs/reference.md#memory-checks) | Trace leaks and invalid reads to your code. |
| [`epitech predeliver`](docs/reference.md#submission-checks) | Check the build, coding style, allowed functions and tests. |
| [`epitech upgrade`](docs/reference.md#updates) | Update now instead of waiting for the weekly timer. |

Work mode gives you a 5-minute break after each focus block and 15 minutes
after every fourth block. [Customize the timer](docs/reference.md#timer-settings).

[Packages](docs/reference.md#packages) · [Install options](docs/reference.md#install-options) · [Uninstall](docs/reference.md#uninstall) · [Development](docs/reference.md#development) · [MIT license](LICENSE)

<sub>Built by <a href="https://elliotmoreau.fr">Elliot Moreau</a>. Independent of Epitech.</sub>
