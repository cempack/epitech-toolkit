package work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// EpiProject is one entry of `epi list`.
type EpiProject struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Module   string `json:"module"`
	Subjects []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"subjects"`
	Bootstrap        string    `json:"bootstrap"`
	InBootstrapPhase bool      `json:"in_bootstrap_phase"`
	LastActivity     time.Time `json:"last_activity"`
}

// ErrOldEpi: the installed epi predates `epi list`.
var ErrOldEpi = errors.New("epi is too old for work mode: run epitech upgrade")

// ListProjects asks epi for the projects, most recently active first.
func ListProjects(ctx context.Context) ([]EpiProject, error) {
	if _, err := exec.LookPath("epi"); err != nil {
		return nil, errors.New("epi isn't installed")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "epi", "list")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if bytes.HasPrefix(bytes.TrimSpace(out), []byte("[")) && err == nil {
		var list []EpiProject
		return list, json.Unmarshal(out, &list)
	}
	// An epi without `list` says so (or prints something else); any other
	// failure (no EPI_ROOT, a timeout) is said as it is, not as "too old".
	msg := strings.TrimSpace(stderr.String())
	if err == nil || strings.Contains(strings.ToLower(msg), "unknown") || strings.Contains(strings.ToLower(msg), "usage") {
		return nil, ErrOldEpi
	}
	if msg == "" {
		msg = err.Error()
	}
	return nil, errors.New("epi list: " + strings.SplitN(msg, "\n", 2)[0])
}

// PickProject chooses what to work on:
//  1. the query, matched against project names (exact, prefix, then part);
//  2. the project the command runs inside of;
//  3. where the last session left off, unless another project saw work
//     since (a commit, a file filed);
//  4. the most recently active project.
func PickProject(list []EpiProject, query, cwd string, last *Project, lastAt time.Time) (*EpiProject, error) {
	if query != "" {
		q := strings.ToLower(query)
		for _, pass := range []func(string) bool{
			func(n string) bool { return n == q },
			func(n string) bool { return strings.HasPrefix(n, q) },
			func(n string) bool { return strings.Contains(n, q) },
		} {
			for i := range list {
				if pass(strings.ToLower(list[i].Name)) {
					return &list[i], nil
				}
			}
		}
		return nil, errors.New("no project matches " + strconv.Quote(query))
	}
	if cwd != "" {
		var best *EpiProject
		for i := range list {
			p := list[i].Path
			if (cwd == p || strings.HasPrefix(cwd, p+string(filepath.Separator))) && (best == nil || len(p) > len(best.Path)) {
				best = &list[i]
			}
		}
		if best != nil {
			return best, nil
		}
	}
	if len(list) == 0 {
		return nil, nil
	}
	if last != nil {
		for i := range list {
			if list[i].Path == last.Path && !list[0].LastActivity.After(lastAt) {
				return &list[i], nil
			}
		}
	}
	return &list[0], nil
}

// SubjectFor picks the PDF to open: the one the last session on this
// project had open, else the bootstrap's while the project is in its
// bootstrap stage, else the main subject.
func SubjectFor(p *EpiProject, last *Project) string {
	if last != nil && last.Path == p.Path && last.Subject != "" {
		for _, s := range p.Subjects {
			if s.Path == last.Subject {
				return s.Path
			}
		}
	}
	want := ""
	if p.InBootstrapPhase {
		want = "bootstrap"
	}
	for _, s := range p.Subjects {
		if s.Kind == want {
			return s.Path
		}
	}
	if len(p.Subjects) > 0 {
		return p.Subjects[0].Path
	}
	return ""
}

// ToProject is the session's view of an epi project.
func (p *EpiProject) ToProject(subject string) *Project {
	out := &Project{Name: p.Name, Path: p.Path, Subject: subject}
	out.Bootstrap = subject != "" && strings.Contains(strings.ToLower(filepath.Base(subject)), "bootstrap")
	return out
}

// Reading position. Papers (like Evince) saves the page it was left on in
// the file's GIO metadata; the page count comes from pdfinfo.

var pagesRe = regexp.MustCompile(`(?m)^Pages:\s+(\d+)`)

// SubjectPages reads where the subject was left (1-based) and its length;
// zeros when unknown.
func SubjectPages(path string) (page, pages int) {
	if path == "" {
		return 0, 0
	}
	if v := gioMeta(path, "metadata::papers::page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			page = n + 1
		}
	} else if v := gioMeta(path, "metadata::evince::page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			page = n + 1
		}
	}
	if out, err := exec.Command("pdfinfo", path).Output(); err == nil {
		if m := pagesRe.FindSubmatch(out); m != nil {
			pages, _ = strconv.Atoi(string(m[1]))
		}
	}
	if pages > 0 && page > pages {
		page = pages
	}
	return page, pages
}

func pdfTitle(path string) string {
	if v := gioMeta(path, "metadata::papers::title"); v != "" {
		return v
	}
	return gioMeta(path, "metadata::evince::title")
}

func gioMeta(path, key string) string {
	out, err := exec.Command("gio", "info", "-a", key, path).Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+":") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+":"))
		}
	}
	return ""
}
