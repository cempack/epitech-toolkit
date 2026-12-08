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

// workInstalled: epitech install or epitech work install set work mode up
// (Omarchy's plugin, or the launcher entry elsewhere).
func workInstalled(e *Env) bool { return work.Installed() }

// stepWork brings the plugin, menu entries and launcher entry to the version of the epitech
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
		return fail("could not update work mode", "epitech work install", err)
	}
	if text == "" || strings.Contains(text, "up to date") {
		return ok("up to date")
	}
	return Outcome{Mark: ui.Updated, Text: "updated", Notes: strings.Split(text, "\n")}
}
