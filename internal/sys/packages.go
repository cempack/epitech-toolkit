package sys

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/env"
)

// ArchPackages is the pacman list install.sh installs (lib/system.sh's
// ARCH_PACKAGES; a test keeps the two equal).
var ArchPackages = []string{
	"base-devel", "git", "gcovr", "csfml", "libjpeg-turbo", "libx11", "freetype2", "libvorbis",
	"openal", "libxi", "libxrandr", "xcb-util-image", "xcb-util", "criterion", "valgrind",
	"x264", "tree", "unzip", "curl", "net-tools", "tcsh", "emacs", "vim", "neovim", "ripgrep", "fd",
	"clang", "clang21", "llvm21-libs", "compiler-rt21", "uv", "gdb", "lazygit", "github-cli",
}

// UbuntuPackages is the apt list besides epitech-cpool (lib/system.sh's
// UBUNTU_PACKAGES).
var UbuntuPackages = []string{
	"git", "curl", "tar", "unzip", "python3", "pipx", "libarchive-tools", "zstd", "locales",
	"emacs", "vim", "ripgrep", "fd-find", "gdb", "gh", "clang",
}

// UbuntuFallbackPackages replace epitech-cpool on a release Epitech's PPA
// doesn't publish for (lib/system.sh adds the same ones).
var UbuntuFallbackPackages = []string{
	"build-essential", "gcovr", "libcsfml-dev", "valgrind", "tcsh", "tree", "net-tools", "x264",
	"libcriterion-dev",
}

// PPASeries are the Ubuntu releases Epitech's PPA publishes for
// (lib/system.sh's EPITECH_PPA_SERIES).
var PPASeries = []string{"noble", "resolute"}

// Packages is the list install.sh installs on this system: on an Ubuntu
// release the PPA doesn't cover, the fallback packages instead of
// epitech-cpool, which apt couldn't find there.
func Packages(os env.OS, series string) []string {
	switch os {
	case env.Arch:
		return slices.Clone(ArchPackages)
	case env.Ubuntu:
		if slices.Contains(PPASeries, series) {
			return append([]string{"epitech-cpool"}, UbuntuPackages...)
		}
		return append(slices.Clone(UbuntuPackages), UbuntuFallbackPackages...)
	}
	return nil
}

// Missing returns the packages of the list that aren't installed, asking the
// package manager once.
func Missing(ctx context.Context, os env.OS, pkgs []string) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	installed := map[string]bool{}
	switch os {
	case env.Arch:
		if !Has("pacman") {
			return nil, fmt.Errorf("pacman isn't on PATH")
		}
		// pacman -Q prints the installed ones and errors about the others.
		r := Run(ctx, Cmd{Name: "pacman", Args: append([]string{"-Q"}, pkgs...), Timeout: 30 * time.Second})
		if r.Err != nil {
			return nil, r.Err
		}
		for _, line := range strings.Split(r.Stdout, "\n") {
			if f := strings.Fields(line); len(f) >= 1 {
				installed[f[0]] = true
			}
		}
		// Groups and provides (base-devel) aren't listed by name: ask
		// one by one for what's left.
		for _, p := range pkgs {
			if !installed[p] && Quick(ctx, 10*time.Second, "pacman", "-Q", p).OK() {
				installed[p] = true
			}
		}
	case env.Ubuntu:
		if !Has("dpkg-query") {
			return nil, fmt.Errorf("dpkg-query isn't on PATH")
		}
		for _, p := range pkgs {
			if AptInstalled(ctx, p) {
				installed[p] = true
			}
		}
	default:
		return nil, nil
	}
	var missing []string
	for _, p := range pkgs {
		if !installed[p] {
			missing = append(missing, p)
		}
	}
	return missing, nil
}

// AptInstalled is true when dpkg says the package is installed.
func AptInstalled(ctx context.Context, pkg string) bool {
	if !Has("dpkg-query") {
		return false
	}
	r := Quick(ctx, 10*time.Second, "dpkg-query", "-W", "-f=${Status}", pkg)
	return r.OK() && strings.Contains(r.Stdout, "install ok installed")
}

// AptVersion is the version dpkg has for a package, or "".
func AptVersion(ctx context.Context, pkg string) string {
	r := Quick(ctx, 10*time.Second, "dpkg-query", "-W", "-f=${Version}", pkg)
	if !r.OK() {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// InstallHint is the command that installs packages here.
func InstallHint(os env.OS, pkgs ...string) string {
	list := strings.Join(pkgs, " ")
	switch os {
	case env.Arch:
		return "sudo pacman -S --needed " + list
	case env.Ubuntu:
		return "sudo apt install " + list
	}
	return "install " + list + " with your package manager"
}

// InstallFix is the command installing one package, by its Arch name and,
// when it differs, its Ubuntu name.
func InstallFix(os env.OS, arch string, ubuntu ...string) string {
	name := arch
	if len(ubuntu) > 0 && ubuntu[0] != "" {
		name = ubuntu[0]
	}
	switch os {
	case env.Ubuntu:
		return "sudo apt install " + name
	case env.Arch:
		return "sudo pacman -S " + arch
	}
	return "install " + name
}
