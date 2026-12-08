package ppa

import "testing"

func TestParsePublished(t *testing.T) {
	tests := []struct {
		name, json, pkg, want string
		err                   bool
	}{
		{"one", `{"entries":[{"binary_package_name":"epiclang","binary_package_version":"20260908135112","self_link":"https://x/1","status":"Published"}]}`, "epiclang", "20260908135112", false},
		{"newest wins", `{"entries":[
			{"binary_package_name":"banana-coding-style-checker","binary_package_version":"20260504094343","status":"Published"},
			{"binary_package_name":"banana-coding-style-checker","binary_package_version":"20261006101948","status":"Published"},
			{"binary_package_name":"banana-coding-style-checker","binary_package_version":"20250101000000","status":"Published"}]}`,
			"banana-coding-style-checker", "20261006101948", false},
		{"superseded skipped", `{"entries":[{"binary_package_name":"epiclang","binary_package_version":"3","status":"Superseded"},{"binary_package_name":"epiclang","binary_package_version":"2","status":"Published"}]}`, "epiclang", "2", false},
		{"other package skipped", `{"entries":[{"binary_package_name":"epiclang-dbg","binary_package_version":"9"},{"binary_package_name":"epiclang","binary_package_version":"1"}]}`, "epiclang", "1", false},
		{"none", `{"entries":[]}`, "epiclang", "", true},
		{"not json", `<html>`, "epiclang", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := ParsePublished([]byte(tc.json), tc.pkg)
			if (err != nil) != tc.err {
				t.Fatalf("err = %v, want error %v", err, tc.err)
			}
			if b.Version != tc.want {
				t.Errorf("version = %q, want %q", b.Version, tc.want)
			}
		})
	}
}

func TestParseFiles(t *testing.T) {
	files, err := ParseFiles([]byte(`[{"url": "https://launchpad.net/~epitech/+archive/ubuntu/ppa/+files/epiclang_20260908135112_amd64.deb", "size": 3804, "sha1": "bea2081929a33ff79f8d45dd8cadc9fd6260d6ee", "sha256": "743ae303b2cf4304fe7803906ffaa48ad93df1f9790df7f6ad2274a4543caa22"}]`))
	if err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
	if files[0].Size != 3804 || files[0].SHA256 != "743ae303b2cf4304fe7803906ffaa48ad93df1f9790df7f6ad2274a4543caa22" {
		t.Errorf("%+v", files[0])
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"20261006101948", "20260908135112", 1},
		{"9", "10", -1},
		{"1.2", "1.10", 1}, // not numbers: compared as strings
		{"5", "5", 0},
	}
	for _, tc := range tests {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
