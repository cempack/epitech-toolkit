package work

import (
	"testing"
	"time"
)

func epiList() []EpiProject {
	mk := func(name, path string, boot bool, at time.Time, kinds ...string) EpiProject {
		p := EpiProject{Name: name, Path: path, InBootstrapPhase: boot, LastActivity: at}
		for _, k := range kinds {
			p.Subjects = append(p.Subjects, struct {
				Path string `json:"path"`
				Kind string `json:"kind"`
			}{"/s/" + name + "-" + k + ".pdf", k})
		}
		return p
	}
	return []EpiProject{
		mk("organized", "/e/organized", false, at(15, 0), "", "bootstrap"),
		mk("my_sudo", "/e/my_sudo", true, at(10, 0), "", "bootstrap"),
		mk("my_sudo_bonus", "/e/my_sudo_bonus", false, at(9, 0), ""),
	}
}

func TestPickProject(t *testing.T) {
	list := epiList()
	cases := []struct {
		query, cwd string
		last       *Project
		lastAt     time.Time
		want       string
	}{
		{"my_sudo", "", nil, time.Time{}, "my_sudo"},
		{"SUDO_B", "", nil, time.Time{}, "my_sudo_bonus"},
		{"org", "", nil, time.Time{}, "organized"},
		{"", "/e/my_sudo_bonus/src", nil, time.Time{}, "my_sudo_bonus"},
		{"", "/e/my_sudo", nil, time.Time{}, "my_sudo"},
		{"", "/home", &Project{Path: "/e/my_sudo"}, at(16, 0), "my_sudo"},
		// organized saw a commit after the last session: it wins.
		{"", "/home", &Project{Path: "/e/my_sudo"}, at(12, 0), "organized"},
		{"", "", nil, time.Time{}, "organized"},
	}
	for _, c := range cases {
		got, err := PickProject(list, c.query, c.cwd, c.last, c.lastAt)
		if err != nil || got == nil || got.Name != c.want {
			t.Errorf("%q %q: got %+v %v, want %s", c.query, c.cwd, got, err, c.want)
		}
	}
	if _, err := PickProject(list, "nope", "", nil, time.Time{}); err == nil {
		t.Error("no match should fail")
	}
	if p, err := PickProject(nil, "", "", nil, time.Time{}); p != nil || err != nil {
		t.Error("empty list: no project, no error")
	}
}

func TestSubjectFor(t *testing.T) {
	list := epiList()
	if s := SubjectFor(&list[1], nil); s != "/s/my_sudo-bootstrap.pdf" {
		t.Errorf("bootstrap phase: %s", s)
	}
	if s := SubjectFor(&list[0], nil); s != "/s/organized-.pdf" {
		t.Errorf("main: %s", s)
	}
	last := &Project{Path: "/e/organized", Subject: "/s/organized-bootstrap.pdf"}
	if s := SubjectFor(&list[0], last); s != "/s/organized-bootstrap.pdf" {
		t.Errorf("where it was left: %s", s)
	}
	if p := list[1].ToProject("/s/my_sudo-bootstrap.pdf"); !p.Bootstrap {
		t.Error("bootstrap flag")
	}
}

func TestReorder(t *testing.T) {
	got := reorder([]string{"organized", "--subject", "bootstrap", "--no-layout"}, map[string]bool{"--subject": true})
	if want := "--subject bootstrap --no-layout organized"; join(got) != want {
		t.Fatalf("%s", join(got))
	}
}

func join(s []string) string {
	out := ""
	for i, w := range s {
		if i > 0 {
			out += " "
		}
		out += w
	}
	return out
}
