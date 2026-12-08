package sys

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/cempack/epitech-toolkit/internal/env"
)

// bashArray reads NAME=( … ) out of lib/system.sh.
func bashArray(t *testing.T, src, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?s)` + name + `=\(\s*(.*?)\)`).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("%s not found in lib/system.sh", name)
	}
	return strings.Fields(m[1])
}

// The installer (bash) and the upgrader (Go) must agree on the packages.
func TestListsMatchLibSystem(t *testing.T) {
	b, err := os.ReadFile("../../lib/system.sh")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if got := bashArray(t, src, "ARCH_PACKAGES"); !slices.Equal(got, ArchPackages) {
		t.Errorf("ARCH_PACKAGES differ:\n bash %v\n go   %v", got, ArchPackages)
	}
	if got := bashArray(t, src, "UBUNTU_PACKAGES"); !slices.Equal(got, UbuntuPackages) {
		t.Errorf("UBUNTU_PACKAGES differ:\n bash %v\n go   %v", got, UbuntuPackages)
	}
	m := regexp.MustCompile(`EPITECH_PPA_SERIES="([^"]*)"`).FindStringSubmatch(src)
	if m == nil || !slices.Equal(strings.Fields(m[1]), PPASeries) {
		t.Errorf("EPITECH_PPA_SERIES differs: %v", m)
	}
	m = regexp.MustCompile(`packages\+=\(([^)]*)\)`).FindStringSubmatch(src)
	if m == nil || !slices.Equal(strings.Fields(m[1]), UbuntuFallbackPackages) {
		t.Errorf("the fallback packages differ: %v", m)
	}
}

// epitech-cpool only exists where the PPA publishes: elsewhere the
// fallback packages are expected instead.
func TestPackagesPerSeries(t *testing.T) {
	if p := Packages(env.Ubuntu, "noble"); p[0] != "epitech-cpool" {
		t.Errorf("noble: %v", p)
	}
	p := Packages(env.Ubuntu, "plucky")
	if slices.Contains(p, "epitech-cpool") || !slices.Contains(p, "libcriterion-dev") {
		t.Errorf("plucky: %v", p)
	}
	if Packages(env.Other, "") != nil {
		t.Error("other: packages")
	}
}

func TestInstallHint(t *testing.T) {
	if got := InstallHint(env.Arch, "gdb", "lazygit"); got != "sudo pacman -S --needed gdb lazygit" {
		t.Error(got)
	}
	if got := InstallHint(env.Ubuntu, "gh"); got != "sudo apt install gh" {
		t.Error(got)
	}
	if got := InstallFix(env.Ubuntu, "github-cli", "gh"); got != "sudo apt install gh" {
		t.Error(got)
	}
}
