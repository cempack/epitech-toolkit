package work

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// PluginID is the Omarchy shell plugin's id and folder name.
const PluginID = "epitech.work"

// OnOmarchy reports an Omarchy desktop: work mode installs only there, since
// it drives Omarchy's shell, menu and launchers.
func OnOmarchy() bool {
	if _, err := exec.LookPath("omarchy"); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(configHome(), "omarchy"))
	return err == nil
}

func configHome() string {
	if c := os.Getenv("XDG_CONFIG_HOME"); c != "" {
		return c
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config")
}

// Install puts work mode into Omarchy: the shell plugin (the bar widget,
// its card and the break screen), the menu entries, the Gemini prompt, and
// the widget on the bar. It returns what it did, one line each, and can run
// again: the plugin is replaced whole, the menu block rewritten, the prompt
// and the bar left alone once there.
func Install(plugin fs.FS, menuBlock, prompt string) ([]string, error) {
	var done []string
	cfg := configHome()

	dest := PluginDir()
	_, statErr := os.Stat(dest)
	first := errors.Is(statErr, fs.ErrNotExist)
	changed, err := syncDir(plugin, dest)
	if err != nil {
		return done, fmt.Errorf("plugin: %w", err)
	}
	if changed {
		done = append(done, "plugin "+dest)
	}

	menu := filepath.Join(cfg, "omarchy", "extensions", "omarchy-menu.jsonc")
	if changed, err := writeMenuBlock(menu, menuBlock); err != nil {
		return done, fmt.Errorf("menu: %w", err)
	} else if changed {
		done = append(done, "menu entries in "+menu)
	}

	promptFile := filepath.Join(cfg, "epitech", "gemini-prompt.md")
	if _, err := os.Stat(promptFile); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(promptFile), 0o755); err != nil {
			return done, err
		}
		if err := os.WriteFile(promptFile, []byte(prompt), 0o644); err != nil {
			return done, err
		}
		done = append(done, "Gemini prompt "+promptFile)
	}

	if first {
		if note := showOnBar(); note != "" {
			done = append(done, note)
		}
	}
	return done, nil
}

// showOnBar enables a newly installed plugin and puts it on the bar. Only
// the first install does this, so an upgrade never brings back a widget the
// user took off. The shell finds a new plugin folder a moment after it
// appears: until then the bar doesn't know the widget, so it retries.
func showOnBar() string {
	exec.Command("omarchy-shell", "shell", "reloadPlugins").Run()
	var out []byte
	var err error
	for try := 0; try < 10; try++ {
		if out, err = exec.Command("omarchy", "plugin", "enable", PluginID).CombinedOutput(); err == nil {
			if out, err = exec.Command("omarchy", "bar", "put", PluginID).CombinedOutput(); err == nil {
				return ""
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return "bar: " + strings.TrimSpace(string(out)) + " (omarchy plugin enable " + PluginID + ", then omarchy bar put " + PluginID + ")"
}

// PluginDir is where Omarchy loads the plugin from.
func PluginDir() string {
	return filepath.Join(configHome(), "omarchy", "plugins", PluginID)
}

// Uninstall removes the plugin and the menu block; history and config stay.
func Uninstall() error {
	cfg := configHome()
	// Disabling takes the widget off the bar and out of the shell's settings;
	// removing the folder alone left both behind.
	exec.Command("omarchy", "plugin", "disable", PluginID).Run()
	if err := os.RemoveAll(PluginDir()); err != nil {
		return err
	}
	_, err := writeMenuBlock(filepath.Join(cfg, "omarchy", "extensions", "omarchy-menu.jsonc"), "")
	return err
}

// syncDir makes dest hold exactly the files of src, swapping the whole
// folder in at once (the shell reloads a plugin when its files change, and
// should never see half of one). It reports whether anything differed.
func syncDir(src fs.FS, dest string) (bool, error) {
	same := true
	want := map[string]bool{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want[p] = true
		a, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(p))); err != nil || string(a) != string(b) {
			same = false
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	_ = filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dest, p)
			if !want[filepath.ToSlash(rel)] {
				same = false
			}
		}
		return nil
	})
	if same {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), "."+PluginID+".new-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(tmp)
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(tmp, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if path.Ext(p) == ".sh" {
			mode = 0o755
		}
		return os.WriteFile(target, data, mode)
	})
	if err != nil {
		return false, err
	}
	old := dest + ".old"
	os.RemoveAll(old)
	if err := os.Rename(dest, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Rename(old, dest)
		return false, err
	}
	os.RemoveAll(old)
	return true, nil
}

const (
	blockStart = "  // epitech-work >>> (managed by epitech install; epitech work uninstall removes this block)"
	blockEnd   = "  // <<< epitech-work"
)

// writeMenuBlock puts block (JSONC members, each ending with a comma)
// between its markers in the menu file, before the closing brace, the way
// other plugins keep theirs. An empty block removes it.
func writeMenuBlock(file, block string) (bool, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		if block == "" {
			return false, nil
		}
		data = []byte("{\n}\n")
	} else if err != nil {
		return false, err
	}
	next, err := MenuWithBlock(string(data), block)
	if err != nil || next == string(data) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return false, err
	}
	// Write through a symlink (dotfiles) and keep the file's mode.
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := file + ".epitech-tmp"
	if err := os.WriteFile(tmp, []byte(next), mode); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, file)
}

// MenuWithBlock returns text with the managed block replaced, added or (for
// an empty block) removed. The block goes before the root object's closing
// brace and carries its own leading comma when the member before it has
// none, so removing it gives back the text exactly as it was.
func MenuWithBlock(text, block string) (string, error) {
	if i := strings.Index(text, strings.TrimSpace(blockStart)); i >= 0 {
		lineStart := strings.LastIndex(text[:i], "\n") + 1
		j := strings.Index(text[i:], strings.TrimSpace(blockEnd))
		if j < 0 {
			return "", errors.New("the epitech-work block has no end marker")
		}
		end := i + j + len(strings.TrimSpace(blockEnd))
		if end < len(text) && text[end] == '\r' {
			end++
		}
		if end < len(text) && text[end] == '\n' {
			end++
		}
		text = text[:lineStart] + text[end:]
	}
	if strings.TrimSpace(block) == "" {
		return text, nil
	}
	marks := jsoncMarks(text)
	if len(marks) == 0 || text[marks[len(marks)-1]] != '}' {
		return "", errors.New("no closing brace")
	}
	close := marks[len(marks)-1]
	needComma := len(marks) >= 2 && text[marks[len(marks)-2]] != ',' && text[marks[len(marks)-2]] != '{'
	// Our block starts on a line of its own, after whatever ends the last
	// member (a comment included).
	lineStart := strings.LastIndex(text[:close], "\n") + 1
	if strings.TrimSpace(text[lineStart:close]) != "" {
		lineStart = close
	}
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	var b strings.Builder
	if lineStart == close && lineStart > 0 && text[lineStart-1] != '\n' {
		b.WriteString(nl)
	}
	b.WriteString(blockStart + nl)
	for i, l := range strings.Split(strings.TrimRight(block, "\r\n"), "\n") {
		l = strings.TrimSpace(l)
		if i == 0 && needComma {
			l = "," + l
		}
		b.WriteString("  " + l + nl)
	}
	b.WriteString(blockEnd + nl)
	return text[:lineStart] + b.String() + text[lineStart:], nil
}

// jsoncMarks lists the offsets of JSON's structural characters ({ } [ ] , :)
// outside strings and comments.
func jsoncMarks(s string) []int {
	var out []int
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return out
			}
			i += end + 3
		case strings.IndexByte("{}[],:", c) >= 0:
			out = append(out, i)
		}
	}
	return out
}
