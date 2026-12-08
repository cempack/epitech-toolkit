package upgrade

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"

	toolkit "github.com/cempack/epitech-toolkit"
	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/deb/debtest"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// The test binary stands in for the epi and epitech binaries a release
// serves: run as "<it> version", it prints $EPITECH_FAKE_VERSION.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "version" && os.Getenv("EPITECH_FAKE_VERSION") != "" {
		fmt.Println(os.Getenv("EPITECH_FAKE_VERSION"))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// world is GitHub and Launchpad, served locally.
type world struct {
	t   *testing.T
	srv *httptest.Server
	mu  sync.Mutex
	// GitHub: repo → latest tag, and tag/asset → content.
	tags   map[string]string
	assets map[string][]byte
	// Launchpad: package → version and .deb, and a wrong hash to publish.
	ppa      map[string]string
	debs     map[string][]byte
	badHash  bool
	requests []string
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, tags: map[string]string{}, assets: map[string][]byte{}, ppa: map[string]string{}, debs: map[string][]byte{}}
	w.srv = httptest.NewServer(http.HandlerFunc(w.serve))
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) serve(rw http.ResponseWriter, r *http.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.requests = append(w.requests, r.Method+" "+r.URL.Path)
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/gh/"):
		rest := strings.TrimPrefix(p, "/gh/")
		parts := strings.SplitN(rest, "/", 5) // owner repo releases kind ...
		if len(parts) < 4 {
			http.NotFound(rw, r)
			return
		}
		repo := parts[0] + "/" + parts[1]
		switch parts[3] {
		case "latest":
			tag, ok := w.tags[repo]
			if !ok {
				http.NotFound(rw, r)
				return
			}
			http.Redirect(rw, r, "/gh/"+repo+"/releases/tag/"+tag, http.StatusFound)
		case "download":
			b, ok := w.assets[repo+"/"+parts[4]]
			if !ok {
				http.NotFound(rw, r)
				return
			}
			rw.Write(b)
		case "expanded_assets":
			tag := parts[4]
			for key, b := range w.assets {
				if strings.HasPrefix(key, repo+"/"+tag+"/") {
					sum := sha256.Sum256(b)
					fmt.Fprintf(rw, `<clipboard-copy aria-label="Copy to clipboard digest for %s" type="button" value="sha256:%s">`+"\n",
						strings.TrimPrefix(key, repo+"/"+tag+"/"), hex.EncodeToString(sum[:]))
				}
			}
		default:
			http.NotFound(rw, r)
		}
	case p == "/devel/~epitech/+archive/ubuntu/ppa":
		name := r.URL.Query().Get("binary_name")
		ver, ok := w.ppa[name]
		entries := []map[string]string{}
		if ok {
			entries = append(entries, map[string]string{"binary_package_name": name, "binary_package_version": ver,
				"status": "Published", "self_link": w.srv.URL + "/devel/~epitech/+archive/ubuntu/ppa/+binarypub/" + name})
		}
		json.NewEncoder(rw).Encode(map[string]any{"entries": entries})
	case strings.HasPrefix(p, "/devel/~epitech/+archive/ubuntu/ppa/+binarypub/"):
		name := strings.TrimPrefix(p, "/devel/~epitech/+archive/ubuntu/ppa/+binarypub/")
		b := w.debs[name]
		sum := sha256.Sum256(b)
		hash := hex.EncodeToString(sum[:])
		if w.badHash {
			hash = strings.Repeat("0", 64)
		}
		json.NewEncoder(rw).Encode([]map[string]any{{"url": w.srv.URL + "/files/" + name + ".deb", "size": len(b), "sha256": hash}})
	case strings.HasPrefix(p, "/files/"):
		rw.Write(w.debs[strings.TrimSuffix(strings.TrimPrefix(p, "/files/"), ".deb")])
	default:
		http.NotFound(rw, r)
	}
}

// release publishes a GitHub release.
func (w *world) release(repo, tag string, assets map[string][]byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tags[repo] = tag
	for name, b := range assets {
		w.assets[repo+"/"+tag+"/"+name] = b
	}
}

func (w *world) publish(pkg, version string, debData []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ppa[pkg] = version
	w.debs[pkg] = debData
}

type home struct {
	dir, bin, fake string
	paths          string
}

// setup points HOME, the XDG directories and every base URL at the test,
// and leaves on PATH only the stand-ins and a few basic commands: never
// the machine's own code, nvim, epiclang or systemctl.
func setup(t *testing.T, w *world) *home {
	t.Helper()
	root := t.TempDir()
	h := &home{dir: filepath.Join(root, "home"), fake: filepath.Join(root, "fake")}
	h.bin = filepath.Join(h.dir, ".local", "bin")
	sysbin := filepath.Join(root, "sysbin")
	for _, d := range []string{h.bin, h.fake, sysbin} {
		os.MkdirAll(d, 0o755)
	}
	for _, tool := range []string{"sh", "bash", "git", "cat", "printf", "echo", "mkdir", "rm", "env", "dirname", "basename", "sed", "grep"} {
		if p, err := exec.LookPath(tool); err == nil {
			os.Symlink(p, filepath.Join(sysbin, tool))
		}
	}
	t.Setenv("HOME", h.dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h.dir, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h.dir, ".local", "share"))
	t.Setenv("PATH", h.fake+":"+sysbin)
	t.Setenv("DUMP_OS", "other")
	t.Setenv("EPITECH_GITHUB_URL", w.srv.URL+"/gh")
	t.Setenv("EPITECH_LAUNCHPAD_API", w.srv.URL+"/devel")
	t.Setenv("EPITECH_GIT_BASE", "file://"+filepath.Join(root, "repos"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	os.WriteFile(filepath.Join(root, "gitconfig"), []byte("[user]\n\tname = t\n\temail = t@example.com\n[init]\n\tdefaultBranch = main\n"), 0o644)
	h.paths = root
	return h
}

func (h *home) script(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.fake, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// repo makes a git repository at repos/<name>.git with files, and returns
// its HEAD.
func (h *home) repo(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(h.paths, "repos", name+".git")
	os.MkdirAll(dir, 0o755)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		run(t, dir, "git", "init", "-q")
	}
	for f, c := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
		os.WriteFile(filepath.Join(dir, f), []byte(c), 0o644)
	}
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "commit", "-qm", "update")
	return strings.TrimSpace(run(t, dir, "git", "rev-parse", "HEAD"))
}

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func upgradeWith(t *testing.T, opts Options, names ...string) (string, int) {
	t.Helper()
	var steps []Step
	for _, s := range Steps() {
		for _, n := range names {
			if s.Name == n {
				steps = append(steps, s)
			}
		}
	}
	var out bytes.Buffer
	code := RunOn(context.Background(), opts, ui.NewPlainBoard(&out, ui.Rows), steps)
	return out.String(), code
}

func expect(t *testing.T, out, want string) {
	t.Helper()
	if !strings.Contains(out, want) {
		t.Fatalf("no %q in:\n%s", want, out)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

const epiclangPy = "import os\nEPICLANG_PLUGINS_DIRS = [\n    '/usr/lib/epiclang/plugins',\n    '/usr/local/lib/epiclang/plugins',\n]\n"

func epiclangDeb(t *testing.T, version string, works bool) []byte {
	script := "#!/bin/sh\n# epiclang " + version + "\n[ \"$1\" = --version ] && echo 'clang version 21'\nexit 0\n"
	if !works {
		script = "#!/bin/sh\necho 'clang-21 not found' >&2\nexit 1\n"
	}
	return debtest.Build(t, ".zst", map[string]string{"usr/bin/epiclang": script, "usr/bin/epiclang.py": epiclangPy})
}

// sharedObject is the smallest ELF shared object for this machine.
func sharedObject() []byte {
	machine := elf.EM_X86_64
	if runtime.GOARCH == "arm64" {
		machine = elf.EM_AARCH64
	}
	h := elf.Header64{Type: uint16(elf.ET_DYN), Machine: uint16(machine), Version: 1, Ehsize: 64, Phentsize: 56, Shentsize: 64}
	copy(h.Ident[:], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, h)
	return b.Bytes()
}

func TestEpiclangAndBanana(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	w.publish("epiclang", "20260908135112", epiclangDeb(t, "1", true))
	w.publish("banana-coding-style-checker", "20261006101948", debtest.Build(t, ".zst", map[string]string{
		"usr/bin/banana-check-repo":                        "#!/bin/sh\nexit 0\n",
		"usr/lib/epiclang-plugin-banana.so.20261006101948": string(sharedObject()),
	}))

	out, code := upgradeWith(t, Options{}, "epiclang", "banana")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	expect(t, out, "[up]   epiclang: installed 20260908135112")
	expect(t, out, "[up]   banana: installed 20261006101948")
	if !strings.Contains(readFile(t, filepath.Join(h.bin, "epiclang.py")), "os.path.expanduser('~/.local/lib/epiclang/plugins')") {
		t.Fatal("epiclang.py not patched")
	}
	if readFile(t, filepath.Join(h.dir, ".local", "share", "epitech-upgrade", "epiclang")) != "20260908135112" {
		t.Fatal("no stamp")
	}
	if !bytes.Equal([]byte(readFile(t, filepath.Join(h.dir, ".local", "lib", "epiclang", "plugins", "epitech-plugin-banana.so"))), sharedObject()) {
		t.Fatal("plugin not installed")
	}

	// Same versions: nothing downloaded.
	w.requests = nil
	out, _ = upgradeWith(t, Options{}, "epiclang", "banana")
	expect(t, out, "[ok]   epiclang: up to date · 20260908135112")
	for _, r := range w.requests {
		if strings.HasPrefix(r, "GET /files/") {
			t.Fatalf("downloaded an installed version: %v", w.requests)
		}
	}

	// A new epiclang that doesn't run: the old one stays, backed up and
	// in place.
	old := readFile(t, filepath.Join(h.bin, "epiclang"))
	w.publish("epiclang", "20270101000000", epiclangDeb(t, "2", false))
	out, code = upgradeWith(t, Options{}, "epiclang")
	if code != 1 {
		t.Fatalf("a broken epiclang should fail:\n%s", out)
	}
	expect(t, out, "[FAIL] epiclang: the new epiclang doesn't work: kept the previous one")
	expect(t, out, "FAILURES: epiclang")
	if readFile(t, filepath.Join(h.bin, "epiclang")) != old {
		t.Fatal("the old epiclang was not restored")
	}
	if readFile(t, filepath.Join(h.dir, ".local", "share", "epitech-upgrade", "epiclang")) != "20260908135112" {
		t.Fatal("the stamp moved on a failed install")
	}
	if readFile(t, filepath.Join(h.dir, ".local", "share", "epitech-upgrade", "backups", "epiclang-bin.1")) != old {
		t.Fatal("no backup")
	}

	// A download that doesn't match Launchpad's hash is never installed.
	w.publish("epiclang", "20270101000000", epiclangDeb(t, "2", true))
	w.badHash = true
	out, _ = upgradeWith(t, Options{}, "epiclang")
	expect(t, out, "doesn't match Launchpad's SHA-256: not installed")
	if readFile(t, filepath.Join(h.bin, "epiclang")) != old {
		t.Fatal("a bad download replaced epiclang")
	}
	w.badHash = false

	// An emptied epiclang (what the bash upgrader left after a failed
	// extraction) is reinstalled even though the stamp matches.
	w.publish("epiclang", "20260908135112", epiclangDeb(t, "1", true))
	os.WriteFile(filepath.Join(h.bin, "epiclang"), nil, 0o755)
	out, _ = upgradeWith(t, Options{}, "epiclang")
	expect(t, out, "[up]   epiclang: reinstalled 20260908135112")
}

func TestBananaForAnotherMachine(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	so := sharedObject()
	so[18] = byte(elf.EM_RISCV) // e_machine
	w.publish("banana-coding-style-checker", "1", debtest.Build(t, ".zst", map[string]string{
		"usr/bin/banana-check-repo": "#!/bin/sh\n", "usr/lib/epiclang-plugin-banana.so.1": string(so),
	}))
	out, _ := upgradeWith(t, Options{}, "banana")
	expect(t, out, "the Banana plugin can't load on this machine")
	if _, err := os.Stat(filepath.Join(h.bin, "banana-check-repo")); err == nil {
		t.Fatal("installed a plugin for another machine")
	}
}

func TestConfigs(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	h.script(t, "emacs", `echo INIT-OK`)
	h.script(t, "vim", `exit 0`)
	head := h.repo(t, "Epitech/epitech-emacs", map[string]string{
		"src/epitech/epitech.el":           ";;; epitech.el --- Epitech settings\n(provide 'epitech)\n",
		"src/site-start.d/epitech-init.el": ";; -*- lexical-binding: t; -*-\n(require 'epitech)\n",
	})
	vimHead := h.repo(t, "Epitech/vim-epitech", map[string]string{"epitech.vim": "\" v1\n"})

	out, code := upgradeWith(t, Options{}, "emacs config", "vim config")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	expect(t, out, "[up]   emacs config: installed "+head[:7])
	expect(t, out, "[up]   vim config: installed "+vimHead[:7])
	el := readFile(t, filepath.Join(h.dir, ".emacs.d", "lisp", "epitech", "epitech.el"))
	if !strings.HasPrefix(el, lexicalCookie+"\n;;; epitech.el --- Epitech settings\n") {
		t.Fatalf("cookie: %q", el)
	}
	expect(t, readFile(t, filepath.Join(h.dir, ".emacs")), `(load "site-start.d/epitech-init.el")`)
	expect(t, readFile(t, filepath.Join(h.dir, ".vimrc")), "source "+h.dir+"/.vim/epitech.vim")

	// Unchanged repositories: nothing cloned, the user's files left alone.
	os.WriteFile(filepath.Join(h.dir, ".emacs.d", "lisp", "epitech", "mine.el"), []byte("; mine\n"), 0o644)
	out, _ = upgradeWith(t, Options{}, "emacs config", "vim config")
	expect(t, out, "[ok]   emacs config: up to date · "+head[:7])

	// A config emacs chokes on is rolled back.
	h.repo(t, "Epitech/epitech-emacs", map[string]string{"src/epitech/epitech.el": "(broken\n"})
	h.script(t, "emacs", `echo "End of file during parsing" >&2; exit 255`)
	out, code = upgradeWith(t, Options{}, "emacs config")
	if code != 1 {
		t.Fatalf("should fail:\n%s", out)
	}
	expect(t, out, "kept the previous one")
	if el2 := readFile(t, filepath.Join(h.dir, ".emacs.d", "lisp", "epitech", "epitech.el")); el2 != el {
		t.Fatalf("not rolled back: %q", el2)
	}
	if readFile(t, filepath.Join(h.dir, ".emacs.d", "lisp", "epitech", "mine.el")) != "; mine\n" {
		t.Fatal("the user's own file was lost")
	}
	entries, _ := os.ReadDir(filepath.Join(h.dir, ".emacs.d", "lisp"))
	if len(entries) != 2 {
		t.Fatalf("leftovers in lisp/: %v", entries)
	}
}

func TestEpiAndSelf(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	self, _ := os.Executable()
	bin, _ := os.ReadFile(self)
	arch := runtime.GOARCH
	sums := func(name string) []byte {
		s := sha256.Sum256(bin)
		return []byte(hex.EncodeToString(s[:]) + "  " + name + "\n")
	}
	w.release("cempack/epi", "v1.2.0", map[string][]byte{"epi-linux-" + arch: bin, "SHA256SUMS": sums("epi-linux-" + arch)})
	t.Setenv("EPITECH_FAKE_VERSION", "epi 1.2.0")
	os.WriteFile(filepath.Join(h.dir, ".bashrc"), []byte("# bash\n"), 0o644)
	out, code := upgradeWith(t, Options{}, "epi")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	expect(t, out, "[up]   epi: installed 1.2.0")
	expect(t, out, "epi hooked into .bashrc")
	out, _ = upgradeWith(t, Options{}, "epi")
	expect(t, out, "[ok]   epi: up to date · 1.2.0")

	// A checksum that doesn't match: nothing replaced.
	w.release("cempack/epi", "v1.3.0", map[string][]byte{"epi-linux-" + arch: append([]byte{}, bin...), "SHA256SUMS": []byte(strings.Repeat("0", 64) + "  epi-linux-" + arch + "\n")})
	out, _ = upgradeWith(t, Options{}, "epi")
	expect(t, out, "doesn't match the release checksum")

	// The toolkit itself: 0.5 installed, 0.7 released.
	saved := buildinfo.Version
	buildinfo.Version = "0.5"
	defer func() { buildinfo.Version = saved }()
	os.Symlink(self, filepath.Join(h.bin, "epitech"))
	// An older install: the bash upgrader and links for the other names, plus
	// someone else's epitech-mem-like file that must stay.
	os.WriteFile(filepath.Join(h.bin, "epitech-upgrade"), []byte("#!/bin/bash\n# epitech-upgrade — the old bash upgrader\n"), 0o755)
	os.Symlink("epitech", filepath.Join(h.bin, "epitech-doctor"))
	os.WriteFile(filepath.Join(h.bin, "epitech-mem"), []byte("#!/bin/sh\n# my own wrapper\n"), 0o755)
	asset := "epitech-linux-" + arch
	w.release(buildinfo.Repo, "toolkit-v0.7", map[string][]byte{asset: bin, "SHA256SUMS": sums(asset)})
	t.Setenv("EPITECH_FAKE_VERSION", "epitech 0.7")
	out, _ = upgradeWith(t, Options{Check: true}, "epitech")
	expect(t, out, "[..]   epitech: 0.5 → 0.7 available")
	expect(t, out, "old names to remove: epitech-upgrade, epitech-doctor")
	if _, err := os.Stat(filepath.Join(h.bin, "epitech-doctor")); err != nil {
		t.Fatal("--check removed a command")
	}
	out, code = upgradeWith(t, Options{}, "epitech")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	expect(t, out, "[up]   epitech: 0.5 → 0.7")
	expect(t, out, "removed epitech-upgrade, epitech-doctor: it's epitech <command> now")
	for _, c := range []string{"epitech-upgrade", "epitech-doctor"} {
		if _, err := os.Lstat(filepath.Join(h.bin, c)); err == nil {
			t.Fatalf("%s is still there", c)
		}
	}
	if _, err := os.Stat(filepath.Join(h.bin, "epitech-mem")); err != nil {
		t.Fatal("removed an epitech-mem that isn't the toolkit's")
	}
	if st, _ := os.Lstat(filepath.Join(h.bin, "epitech")); !st.Mode().IsRegular() {
		t.Fatal("the binary wasn't replaced")
	}
}

func TestVSCodeAndNvim(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	state := filepath.Join(h.paths, "code.state")
	h.script(t, "code", `case "$1" in
--list-extensions) [ -f `+state+` ] && cat `+state+`; echo other.ext@1.0.0 ;;
--install-extension) echo "cempack.epitech@0.1.12" > `+state+`; echo "$@" >> `+state+`.calls ;;
esac`)
	vsix := zipWith(t, map[string]string{"extension/package.json": `{"name":"epitech","version":"0.1.12"}`})
	w.release("cempack/epitech.nvim", "vscode-v0.1.12", map[string][]byte{"epitech.vsix": vsix})

	// The managed spec of an older version, a LazyVim config, and
	// epitech.nvim installed by lazy.nvim from a repository that moved on.
	config := filepath.Join(h.dir, ".config", "nvim")
	os.MkdirAll(filepath.Join(config, "lua", "config"), 0o755)
	os.MkdirAll(filepath.Join(config, "lua", "plugins"), 0o755)
	os.WriteFile(filepath.Join(config, "init.lua"), []byte(`require("config.lazy")`), 0o644)
	os.WriteFile(filepath.Join(config, "lua", "config", "lazy.lua"), []byte(`{ "LazyVim/LazyVim" }`), 0o644)
	spec := filepath.Join(config, "lua", "plugins", "epitech-dump-arch.lua")
	os.WriteFile(spec, []byte(SpecMarker+". Re-run the installer to update this file.\n-- old\n"), 0o644)
	first := h.repo(t, "cempack/epitech.nvim", map[string]string{"README.md": "v1"})
	plugin := filepath.Join(h.dir, ".local", "share", "nvim", "lazy", "epitech.nvim")
	run(t, h.paths, "git", "clone", "-q", "file://"+filepath.Join(h.paths, "repos", "cempack/epitech.nvim.git"), plugin)
	second := h.repo(t, "cempack/epitech.nvim", map[string]string{"README.md": "v2"})
	nvimLog := filepath.Join(h.paths, "nvim.log")
	h.script(t, "nvim", `echo "$@" >> `+nvimLog+`; git -C `+plugin+` pull -q`)
	h.script(t, "clang-format", `echo "clang-format version 21.1.8"`)
	h.script(t, "mbake", `exit 0`)

	before := snapshot(t, h.dir)
	out, _ := upgradeWith(t, Options{Check: true}, "vs code", "epitech.nvim")
	expect(t, out, "[..]   vs code: code: not installed → 0.1.12 available")
	expect(t, out, "[..]   epitech.nvim: LazyVim spec update, "+first[:7]+" → "+second[:7]+" available")
	if after := snapshot(t, h.dir); after != before {
		t.Fatalf("--check changed files:\n%s\nvs\n%s", before, after)
	}

	out, code := upgradeWith(t, Options{}, "vs code", "epitech.nvim")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	expect(t, out, "[up]   vs code: code: installed 0.1.12")
	expect(t, out, "[up]   epitech.nvim: "+first[:7]+" → "+second[:7])
	expect(t, out, "managed LazyVim spec updated")
	if readFile(t, spec) != string(toolkit.LazyVimSpec) {
		t.Fatal("spec not updated")
	}
	expect(t, readFile(t, nvimLog), "--headless +Lazy! update epitech.nvim +qa")

	// Up to date: lazy.nvim isn't even started.
	os.Remove(nvimLog)
	out, _ = upgradeWith(t, Options{}, "vs code", "epitech.nvim")
	expect(t, out, "[ok]   vs code: code: up to date · 0.1.12")
	expect(t, out, "[ok]   epitech.nvim: up to date · "+second[:7])
	if _, err := os.Stat(nvimLog); err == nil {
		t.Fatal("nvim started for an up-to-date plugin")
	}
}

func TestTimerUnits(t *testing.T) {
	w := newWorld(t)
	h := setup(t, w)
	dir := filepath.Join(h.dir, ".config", "systemd", "user")
	os.MkdirAll(dir, 0o755)
	old := "[Service]\nType=oneshot\nExecStart=%h/.local/bin/epitech-upgrade\n"
	os.WriteFile(filepath.Join(dir, "epitech-upgrade.service"), []byte(old), 0o644)
	out, _ := upgradeWith(t, Options{Check: true}, "timer")
	expect(t, out, "unit update available")
	out, _ = upgradeWith(t, Options{}, "timer")
	expect(t, out, "[up]   timer: units updated")
	expect(t, readFile(t, filepath.Join(dir, "epitech-upgrade.service")), "Environment=PATH=%h/.local/bin:")
}

func snapshot(t *testing.T, dir string) string {
	var lines []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, _ := d.Info()
		lines = append(lines, fmt.Sprintf("%s %d %s", p, info.Size(), info.ModTime()))
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func zipWith(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, content := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(content))
	}
	zw.Close()
	return b.Bytes()
}

func TestOldUpgraderStaysWhileTheTimerRunsIt(t *testing.T) {
	bin, units := t.TempDir(), t.TempDir()
	os.Symlink("epitech", filepath.Join(bin, "epitech-upgrade"))
	os.Symlink("epitech", filepath.Join(bin, "epitech-predeliver"))
	service := filepath.Join(units, "epitech-upgrade.service")
	os.WriteFile(service, []byte("[Service]\nExecStart=%h/.local/bin/epitech-upgrade\n"), 0o644)
	removed, err := RemoveOldCommands(bin, units)
	if err != nil || strings.Join(removed, " ") != "epitech-predeliver" {
		t.Fatalf("removed %v, %v", removed, err)
	}
	os.WriteFile(service, []byte("[Service]\nExecStart=%h/.local/bin/epitech upgrade\n"), 0o644)
	if removed, _ := RemoveOldCommands(bin, units); strings.Join(removed, " ") != "epitech-upgrade" {
		t.Fatalf("removed %v once the timer runs epitech upgrade", removed)
	}
}
