package upgrade

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// VSCodeCLIs are the VS Code command-line tools looked for.
var VSCodeCLIs = []string{"code", "codium", "code-oss", "code-insiders"}

const (
	vscodeRepo = "cempack/epitech.nvim"
	vscodeID   = "cempack.epitech"
)

// VSCodeInstalled is the version of the Epitech extension in one VS Code,
// or "".
func VSCodeInstalled(ctx context.Context, cli string) string {
	r := sys.Quick(ctx, 60*time.Second, cli, "--list-extensions", "--show-versions")
	for _, line := range strings.Split(r.Stdout, "\n") {
		id, ver, ok := strings.Cut(strings.TrimSpace(line), "@")
		if ok && strings.EqualFold(id, vscodeID) {
			return ver
		}
	}
	return ""
}

// VsixVersion reads the version out of a .vsix (a zip with
// extension/package.json): the download is checked to be the extension it
// claims to be.
func VsixVersion(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("not a .vsix (zip): %w", err)
	}
	for _, f := range zr.File {
		if f.Name != "extension/package.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		if err != nil {
			return "", err
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(b, &pkg); err != nil {
			return "", err
		}
		return pkg.Version, nil
	}
	return "", errors.New("no extension/package.json in the .vsix")
}

func stepVSCode(ctx context.Context, e *Env, t *ui.Task) Outcome {
	var clis []string
	for _, c := range VSCodeCLIs {
		if sys.Has(c) {
			clis = append(clis, c)
		}
	}
	if len(clis) == 0 {
		return skip("no VS Code found (code, codium, code-oss): extension skipped")
	}
	t.Progress("asking GitHub…")
	installed := make([]string, len(clis))
	var wg sync.WaitGroup
	for i, c := range clis {
		wg.Go(func() { installed[i] = VSCodeInstalled(ctx, c) })
	}
	tag, err := e.Net.LatestTag(ctx, vscodeRepo)
	wg.Wait()
	if err != nil {
		return fail("could not find the latest Epitech extension release", "check your connection, then epitech upgrade", err)
	}
	if !strings.HasPrefix(tag, "vscode-v") {
		return fail("could not find the latest Epitech extension release", "", fmt.Errorf("the latest release of %s is %s", vscodeRepo, tag))
	}
	version := strings.TrimPrefix(tag, "vscode-v")

	var lines, todo []string
	var todoIdx []int
	for i, c := range clis {
		switch {
		case installed[i] == version && !e.Force:
			lines = append(lines, c+": up to date · "+version)
		case e.Check:
			from := installed[i]
			if from == "" {
				from = "not installed"
			}
			todo = append(todo, c+": "+from+" → "+version+" available")
		default:
			todoIdx = append(todoIdx, i)
		}
	}
	if e.Check {
		if len(todo) == 0 {
			return Outcome{Mark: ui.OK, Text: strings.Join(lines, ", ")}
		}
		return Outcome{Mark: ui.Available, Text: strings.Join(todo, ", ")}
	}
	if len(todoIdx) == 0 {
		return Outcome{Mark: ui.OK, Text: strings.Join(lines, ", ")}
	}

	t.Progress("downloading %s…", version)
	url := netx.AssetURL(vscodeRepo, tag, "epitech.vsix")
	data, err := e.Net.Get(ctx, url, 64<<20)
	if err != nil {
		return fail("could not download the Epitech extension", "", err)
	}
	var notes []string
	if digests, err := e.Net.AssetDigests(ctx, vscodeRepo, tag); err == nil && digests["epitech.vsix"] != "" {
		if got := netx.SHA256(data); got != digests["epitech.vsix"] {
			return fail("the extension doesn't match the release's SHA-256: not installed", "", fmt.Errorf("got %s, want %s", got, digests["epitech.vsix"]))
		}
	} else {
		notes = append(notes, "GitHub showed no checksum: checked the package instead")
	}
	if v, err := VsixVersion(data); err != nil || v != version {
		if err == nil {
			err = fmt.Errorf("the package says %s", v)
		}
		return fail("the download isn't the Epitech extension "+version+": not installed", "", err)
	}
	dir, err := e.TempDir("vscode")
	if err != nil {
		return fail("no temporary directory", "", err)
	}
	vsix := filepath.Join(dir, "epitech.vsix")
	if err := os.WriteFile(vsix, data, 0o644); err != nil {
		return fail("could not write the extension", "", err)
	}
	failed := false
	for _, i := range todoIdx {
		c := clis[i]
		t.Progress("installing in %s…", c)
		r := sys.Run(ctx, sys.Cmd{Name: c, Args: []string{"--install-extension", vsix, "--force"}, Timeout: 3 * time.Minute})
		if !r.OK() {
			failed = true
			notes = append(notes, c+": could not install (try: "+c+" --install-extension "+url+")")
			continue
		}
		from := installed[i]
		if from == "" {
			lines = append(lines, c+": installed "+version)
		} else {
			lines = append(lines, c+": "+from+" → "+version)
		}
	}
	if failed {
		o := fail("could not install the Epitech extension everywhere", "", nil)
		o.Notes = append(lines, notes...)
		return o
	}
	return Outcome{Mark: ui.Updated, Text: strings.Join(lines, ", "), Notes: notes}
}
