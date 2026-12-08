package upgrade

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cempack/epitech-toolkit/internal/ui"
	"github.com/cempack/epitech-toolkit/internal/work"
)

// workInstalled: work mode's plugin is in Omarchy (epitech install or
// epitech work install put it there).
func workInstalled(e *Env) bool {
	_, err := os.Stat(work.PluginDir())
	return err == nil
}

// stepWork brings the plugin and menu entries to the version of the epitech
// binary on disk, which the epitech step may just have replaced: it runs that
// binary rather than using this one's embedded files.
func stepWork(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if e.Check {
		return skip("checked on the next upgrade")
	}
	bin := filepath.Join(e.P.Bin, "epitech")
	if _, err := os.Stat(bin); err != nil {
		bin, _ = os.Executable()
	}
	out, err := exec.CommandContext(ctx, bin, "work", "install").CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return fail("could not update the work mode plugin", "epitech work install", err)
	}
	if text == "" || strings.Contains(text, "up to date") {
		return ok("up to date")
	}
	return Outcome{Mark: ui.Updated, Text: "plugin updated", Notes: strings.Split(text, "\n")}
}
