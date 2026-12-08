package work

import (
	"io/fs"
	"strings"

	toolkit "github.com/cempack/epitech-toolkit"
)

// The files `epitech work install` puts into Omarchy come embedded in the
// binary, so an upgrade of epitech carries the plugin's new version.
func init() {
	plugin, err := fs.Sub(toolkit.WorkPlugin, "work/epitech.work")
	if err == nil {
		Assets.Plugin = plugin
	}
	Assets.MenuBlock = MenuEntries(toolkit.WorkMenu)
	Assets.Prompt = toolkit.WorkPrompt
}

// MenuEntries are the rows of work/omarchy-menu.jsonc, the lines between
// its "omarchy-epitech-work" markers: the file itself is a whole JSONC
// object (braces, a header), and pasted whole into the user's menu file it
// made that file invalid, and the Omarchy menu dropped every extension.
func MenuEntries(file string) string {
	_, rest, ok := strings.Cut(file, "// omarchy-epitech-work >>>")
	if !ok {
		return ""
	}
	if i := strings.Index(rest, "\n"); i >= 0 {
		rest = rest[i+1:]
	}
	entries, _, ok := strings.Cut(rest, "// <<< omarchy-epitech-work")
	if !ok {
		return ""
	}
	return strings.TrimRight(entries, " \t\n") + "\n"
}
