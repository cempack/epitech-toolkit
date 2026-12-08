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

// The block install writes is the shipped one's rows only, and the menu
// file stays JSONC with them in, including a file an earlier install broke
// by pasting the whole asset (braces and all).
func TestShippedMenuBlockKeepsTheFileValid(t *testing.T) {
	if Assets.MenuBlock == "" || strings.Contains(Assets.MenuBlock, "{\n") || strings.Contains(Assets.MenuBlock, ">>>") {
		t.Fatalf("menu block isn't just the rows:\n%s", Assets.MenuBlock)
	}
	broken := "{\n  \"a\": {\"label\": \"A\"},\n  // epitech-work >>> (managed by epitech install; epitech work uninstall removes this block)\n  {\n  \"work\": {\"label\": \"Work\"},\n  }\n  // <<< epitech-work\n}\n"
	for _, start := range []string{mustRead(t, "testdata/menu.jsonc"), "{\n}\n", broken} {
		with, err := MenuWithBlock(start, Assets.MenuBlock)
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(jsoncToJSON(with)), &v); err != nil {
			t.Fatalf("not JSONC any more: %v\n%s", err, with)
		}
		for _, id := range []string{"work", "work.start", "work.stats"} {
			if v[id] == nil {
				t.Errorf("%s missing:\n%s", id, with)
			}
		}
	}
}
