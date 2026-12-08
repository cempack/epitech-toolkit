package work

import (
	"io/fs"

	toolkit "github.com/cempack/epitech-toolkit"
)

// The files `epitech work install` puts into Omarchy come embedded in the
// binary, so an upgrade of epitech carries the plugin's new version.
func init() {
	plugin, err := fs.Sub(toolkit.WorkPlugin, "work/epitech.work")
	if err == nil {
		Assets.Plugin = plugin
	}
	Assets.MenuBlock = toolkit.WorkMenu
	Assets.Prompt = toolkit.WorkPrompt
}
