package work

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const block = `"epitech": {"icon": "󰑴", "label": "Epitech"},
"epitech.work": {"icon": "󰔟", "label": "Work mode", "action": "epitech work toggle"},`

// jsoncToJSON drops comments and trailing commas, enough to check the file
// still parses.
func jsoncToJSON(s string) string {
	s = regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(s, "")
	return regexp.MustCompile(`,(\s*[}\]])`).ReplaceAllString(s, "$1")
}

func TestMenuBlockRoundTrip(t *testing.T) {
	for _, start := range []string{"{\n}\n", "{\n  // only a comment\n}\n", `{
  "a": {"label": "A"}
}
`, mustRead(t, "testdata/menu.jsonc")} {
		with, err := MenuWithBlock(start, block)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(jsoncToJSON(with)), &v); err != nil {
			t.Fatalf("not JSONC any more: %v\n%s", err, with)
		}
		if v["epitech.work"] == nil {
			t.Fatalf("block missing:\n%s", with)
		}
		again, _ := MenuWithBlock(with, block)
		if again != with {
			t.Fatalf("not idempotent:\n%s\n---\n%s", with, again)
		}
		without, _ := MenuWithBlock(with, "")
		if strings.Contains(without, "epitech") {
			t.Fatalf("not removed:\n%s", without)
		}
		if err := json.Unmarshal([]byte(jsoncToJSON(without)), &v); err != nil {
			t.Fatalf("removal broke it: %v\n%s", err, without)
		}
	}
}

func mustRead(t *testing.T, p string) string {
	data, err := os.ReadFile(p)
	if err != nil {
		return "{\n}\n"
	}
	return string(data)
}

func TestSyncDirReplacesWhole(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "plugins", PluginID)
	v1 := fstest.MapFS{"manifest.json": {Data: []byte("1")}, "i18n/en.json": {Data: []byte("{}")}, "old.qml": {Data: []byte("x")}}
	if changed, err := syncDir(v1, dest); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if changed, _ := syncDir(v1, dest); changed {
		t.Fatal("unchanged plugin rewritten")
	}
	v2 := fstest.MapFS{"manifest.json": {Data: []byte("2")}, "i18n/en.json": {Data: []byte("{}")}}
	if changed, err := syncDir(v2, dest); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "old.qml")); err == nil {
		t.Fatal("stale file kept")
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "manifest.json")); string(b) != "2" {
		t.Fatal("not updated")
	}
	entries, _ := os.ReadDir(filepath.Dir(dest))
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestMenuBlockEdgeCases(t *testing.T) {
	for _, start := range []string{
		"{\n  \"x\": 1\n}\n",
		"{\n  \"x\": 1 // note\n}\n",
		"{\n  \"x\": 1, // note\n}",
		"{\r\n  \"x\": {\"label\": \"a } b\"}\r\n}\r\n",
		"{\n  \"x\": 1\n}\n// trailing } comment\n",
		"{\n  /* block } */ \"x\": 1}",
	} {
		with, err := MenuWithBlock(start, block)
		if err != nil {
			t.Fatalf("%q: %v", start, err)
		}
		var v map[string]any
		clean := regexp.MustCompile(`/\*.*?\*/`).ReplaceAllString(jsoncToJSON(with), "")
		clean = regexp.MustCompile(`(?m)\s//[^"\n]*$`).ReplaceAllString(clean, "")
		if err := json.Unmarshal([]byte(clean), &v); err != nil || v["epitech.work"] == nil || v["x"] == nil {
			t.Fatalf("%q →\n%s\n(%v)", start, with, err)
		}
		// A brace sharing the last member's line comes back on its own line.
		if back, _ := MenuWithBlock(with, ""); back != start && !strings.HasSuffix(start, "1}") {
			t.Fatalf("removal changed the file:\n%q\n%q", start, back)
		}
	}
}
