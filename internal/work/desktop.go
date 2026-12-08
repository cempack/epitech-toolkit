package work

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Setup installs work mode for this desktop and returns what it did, one
// line each. On Omarchy: the bar plugin and the menu entries (Install).
// Anywhere else: a launcher entry, "Work mode", that opens the dashboard,
// with Start/Pause, Skip and Stop as its actions (right click in GNOME's
// and KDE's launchers). The Gemini prompt either way. It can run again.
func Setup(plugin fs.FS, menuBlock, prompt string) ([]string, error) {
	if OnOmarchy() {
		done, err := Install(plugin, menuBlock, prompt)
		// The Omarchy menu has work mode: no second entry in its launcher.
		if os.Remove(DesktopFile()) == nil {
			done = append(done, "removed the launcher entry: the Omarchy menu has work mode")
		}
		return done, err
	}
	var done []string
	note, err := writePrompt(prompt)
	if err != nil {
		return done, err
	}
	if note != "" {
		done = append(done, note)
	}
	changed, err := writeIfChanged(DesktopFile(), desktopEntry(installedSelf()))
	if err != nil {
		return done, fmt.Errorf("launcher entry: %w", err)
	}
	if changed {
		done = append(done, "launcher entry "+DesktopFile())
	}
	return done, nil
}

// installedSelf is the epitech the launcher runs: ~/.local/bin/epitech
// when it's there (upgrades replace it in place), else this one.
func installedSelf() string {
	home, _ := os.UserHomeDir()
	if p := filepath.Join(home, ".local", "bin", "epitech"); fileExists(p) {
		return p
	}
	return self()
}

// Installed reports whether Setup ran: the plugin or the launcher entry.
func Installed() bool {
	for _, p := range []string{PluginDir(), DesktopFile()} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// DesktopFile is the launcher entry, in ~/.local/share/applications.
func DesktopFile() string {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "applications", "epitech-work.desktop")
}

func desktopEntry(bin string) string {
	// The desktop entry spec's quoting: in double quotes, \ and " escaped.
	if strings.ContainsAny(bin, " \t\"'\\") {
		bin = `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`).Replace(bin) + `"`
	}
	return `[Desktop Entry]
# Written by epitech work install; epitech work uninstall removes it.
Type=Application
Name=Work mode
GenericName=Pomodoro
Comment=Study sessions: a pomodoro, your daily goal, your stats
Icon=appointment-soon
Exec=` + bin + ` work stats --window
Terminal=false
Categories=Utility;Education;
Keywords=pomodoro;focus;study;epitech;timer;work;
Actions=toggle;skip;stop;

[Desktop Action toggle]
Name=Start, pause or resume
Exec=` + bin + ` work toggle

[Desktop Action skip]
Name=Skip to the next phase
Exec=` + bin + ` work skip

[Desktop Action stop]
Name=End the session
Exec=` + bin + ` work stop
`
}

// writePrompt puts the Gemini prompt in place once; after that it's yours.
func writePrompt(prompt string) (string, error) {
	file := filepath.Join(configHome(), "epitech", "gemini-prompt.md")
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, []byte(prompt), 0o644); err != nil {
		return "", err
	}
	return "Gemini prompt " + file, nil
}

func writeIfChanged(file, text string) (bool, error) {
	if old, err := os.ReadFile(file); err == nil && string(old) == text {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return false, err
	}
	tmp := file + ".epitech-tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, file)
}
