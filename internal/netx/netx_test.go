package netx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSHA256SUMS(t *testing.T) {
	sums := "aaaa  short\n" +
		"1111111111111111111111111111111111111111111111111111111111111111  epi-linux-amd64\n" +
		"2222222222222222222222222222222222222222222222222222222222222222 *epi-linux-arm64\n"
	tests := map[string]string{
		"epi-linux-amd64": "1111111111111111111111111111111111111111111111111111111111111111",
		"epi-linux-arm64": "2222222222222222222222222222222222222222222222222222222222222222",
		"short":           "",
		"missing":         "",
	}
	for name, want := range tests {
		if got := ParseSHA256SUMS(sums, name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestParseAssetDigests(t *testing.T) {
	html := `<clipboard-copy id="clipboard-button-sha256:bb48" aria-label="Copy to clipboard digest for nvim-linux-x86_64.tar.gz" type="button" value="sha256:bb488a65a18b75c4bf35f128ac91b962eab845ba0e89685f33609b70f6090a12" data-view-component="true">`
	d := ParseAssetDigests(html)
	if d["nvim-linux-x86_64.tar.gz"] != "bb488a65a18b75c4bf35f128ac91b962eab845ba0e89685f33609b70f6090a12" {
		t.Fatalf("%v", d)
	}
}

func TestTagFromLocation(t *testing.T) {
	tests := []struct {
		loc, want string
		err       bool
	}{
		{"https://github.com/cempack/epi/releases/tag/v1.2.0", "v1.2.0", false},
		{"/cempack/epitech-toolkit/releases/tag/toolkit-v0.12", "toolkit-v0.12", false},
		{"https://github.com/cempack/epi/releases", "", true},
	}
	for _, tc := range tests {
		got, err := tagFromLocation(tc.loc)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("%s: %q, %v", tc.loc, got, err)
		}
	}
}

func TestParseRefsHead(t *testing.T) {
	adv := "001e# service=git-upload-pack\n0000" +
		"0050b97cab4bd988dc2a8432664dd43b4656d9931ce3 HEAD\x00multi_ack symref=HEAD:refs/heads/master\n" +
		"003fb97cab4bd988dc2a8432664dd43b4656d9931ce3 refs/heads/master\n0000"
	got, err := ParseRefsHead([]byte(adv))
	if err != nil || got != "b97cab4bd988dc2a8432664dd43b4656d9931ce3" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := ParseRefsHead([]byte("<html>")); err == nil {
		t.Error("no error for HTML")
	}
	if _, err := ParseRefsHead([]byte("001e# service=git-upload-pack\n0000")); err == nil {
		t.Error("no error for an empty repository")
	}
}

func TestHTTPSRemote(t *testing.T) {
	tests := map[string]string{
		"git@github.com:cempack/epitech.nvim.git":     "https://github.com/cempack/epitech.nvim.git",
		"https://github.com/cempack/epitech.nvim.git": "https://github.com/cempack/epitech.nvim.git",
		"https://github.com/cempack/epitech.nvim":     "https://github.com/cempack/epitech.nvim.git",
		"ssh://git@github.com/cempack/epitech.nvim":   "https://github.com/cempack/epitech.nvim.git",
		"https://gitlab.com/a/b.git":                  "https://gitlab.com/a/b.git",
	}
	for in, want := range tests {
		if got := HTTPSRemote(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestRetriesServerErrors(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(502)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	b, err := New().Get(context.Background(), srv.URL, 10)
	if err != nil || string(b) != "ok" || calls != 3 {
		t.Fatalf("%q %v after %d calls", b, err, calls)
	}
}

func TestNoRetryOn404(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(404)
	}))
	defer srv.Close()
	if _, err := New().Get(context.Background(), srv.URL, 10); err == nil || calls != 1 {
		t.Fatalf("err %v after %d calls", err, calls)
	}
}

func TestLatestTag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cempack/epi/releases/latest" {
			http.Redirect(w, r, "/cempack/epi/releases/tag/v1.2.0", http.StatusFound)
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	t.Setenv("EPITECH_GITHUB_URL", srv.URL)
	tag, err := New().LatestTag(context.Background(), "cempack/epi")
	if err != nil || tag != "v1.2.0" {
		t.Fatalf("%q %v", tag, err)
	}
}
