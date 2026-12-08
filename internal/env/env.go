// Package env knows where things live on this machine: the home directory,
// the XDG directories, ~/.local, the upgrader's state, and which
// distribution this is.
package env

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Paths are the directories every command works with. They come from HOME
// and the XDG variables, so tests point them at a temporary directory.
type Paths struct {
	Home       string
	Prefix     string // ~/.local
	Bin        string // ~/.local/bin
	DataHome   string // $XDG_DATA_HOME or ~/.local/share
	ConfigHome string // $XDG_CONFIG_HOME or ~/.config
	// StateDir keeps the upgrader's stamps. It stays under ~/.local/share
	// whatever XDG_DATA_HOME says: that's where the bash upgrader put them.
	StateDir  string
	BackupDir string
	// LegacyDir is the project's former name, where existing installs keep
	// their data (the Neovim copy, remembered allowed lists).
	LegacyDir string
}

// Current returns the paths for the running user.
func Current() Paths {
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	prefix := filepath.Join(home, ".local")
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(prefix, "share")
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	state := filepath.Join(prefix, "share", "epitech-upgrade")
	return Paths{
		Home:       home,
		Prefix:     prefix,
		Bin:        filepath.Join(prefix, "bin"),
		DataHome:   data,
		ConfigHome: config,
		StateDir:   state,
		BackupDir:  filepath.Join(state, "backups"),
		LegacyDir:  filepath.Join(prefix, "share", "epitech-dump-arch"),
	}
}

// Tilde shortens a path under the home directory to ~/….
func (p Paths) Tilde(path string) string {
	if p.Home != "" && (path == p.Home || strings.HasPrefix(path, p.Home+"/")) {
		return "~" + strings.TrimPrefix(path, p.Home)
	}
	return path
}

// EnsureLocalBinOnPath puts ~/.local/bin in front of PATH when it's missing:
// the systemd user manager leaves it out, and that's where Ubuntu installs
// keep clang-format, uv, nvim and mbake.
func EnsureLocalBinOnPath(p Paths) {
	path := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(path) {
		if dir == p.Bin {
			return
		}
	}
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	os.Setenv("PATH", p.Bin+string(os.PathListSeparator)+path)
}

// OS is the distribution family: "arch", "ubuntu" (apt-based) or "other".
type OS string

const (
	Arch   OS = "arch"
	Ubuntu OS = "ubuntu"
	Other  OS = "other"
)

// OSRelease reads /etc/os-release (or EPITECH_OS_RELEASE, for tests).
func OSRelease() map[string]string {
	path := os.Getenv("EPITECH_OS_RELEASE")
	if path == "" {
		path = "/etc/os-release"
	}
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		out[k] = strings.Trim(v, `"'`)
	}
	return out
}

// DetectOS is the distribution family. DUMP_OS overrides it, as in the bash
// scripts (tests use it).
func DetectOS() OS {
	if v := os.Getenv("DUMP_OS"); v != "" {
		return OS(v)
	}
	return osFrom(OSRelease())
}

func osFrom(rel map[string]string) OS {
	ids := " " + rel["ID"] + " " + rel["ID_LIKE"] + " "
	switch {
	case strings.Contains(ids, " arch "):
		return Arch
	case strings.Contains(ids, " ubuntu "), strings.Contains(ids, " debian "):
		return Ubuntu
	}
	return Other
}

// PrettyName is the distribution's name for people ("Omarchy", "Ubuntu 24.04 LTS").
func PrettyName() string {
	if n := OSRelease()["PRETTY_NAME"]; n != "" {
		return n
	}
	return "unknown"
}

// UbuntuSeries is the release codename ("noble", "resolute").
func UbuntuSeries() string {
	rel := OSRelease()
	if s := rel["UBUNTU_CODENAME"]; s != "" {
		return s
	}
	return rel["VERSION_CODENAME"]
}

// Arch is the machine as release assets name it: "amd64" or "arm64", or ""
// for one nothing is built for.
func GoArch() string {
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return runtime.GOARCH
	}
	return ""
}

// ReleaseArch is the machine as Neovim and lazygit name it: x86_64 or arm64.
func ReleaseArch() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "x86_64"
}
