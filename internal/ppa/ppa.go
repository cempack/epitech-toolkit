// Package ppa asks Launchpad for the packages of Epitech's PPA
// (ppa:epitech/ppa): the latest published version of a binary package, and
// its .deb's URL, size and SHA-256 as Launchpad publishes them.
package ppa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/cempack/epitech-toolkit/internal/netx"
)

// API is Launchpad's web service (the devel version: 1.0 has no
// binaryFileUrls with hashes), or EPITECH_LAUNCHPAD_API (tests).
func API() string {
	if v := os.Getenv("EPITECH_LAUNCHPAD_API"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://api.launchpad.net/devel"
}

const archive = "/~epitech/+archive/ubuntu/ppa"

// Series is the Ubuntu release and architecture whose builds are installed
// under ~/.local (the newest the PPA publishes for).
const Series = "resolute/amd64"

// Binary is a published binary package.
type Binary struct {
	Name     string
	Version  string
	SelfLink string
}

// File is a .deb as Launchpad describes it.
type File struct {
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type entry struct {
	BinaryPackageName    string `json:"binary_package_name"`
	BinaryPackageVersion string `json:"binary_package_version"`
	SelfLink             string `json:"self_link"`
	Status               string `json:"status"`
}

// ParsePublished picks the newest published version out of a
// getPublishedBinaries answer.
func ParsePublished(data []byte, pkg string) (Binary, error) {
	var doc struct {
		Entries []entry `json:"entries"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Binary{}, fmt.Errorf("Launchpad's answer isn't JSON: %w", err)
	}
	var best *entry
	for i := range doc.Entries {
		e := &doc.Entries[i]
		if e.BinaryPackageVersion == "" || (e.BinaryPackageName != "" && e.BinaryPackageName != pkg) {
			continue
		}
		if e.Status != "" && e.Status != "Published" {
			continue
		}
		if best == nil || CompareVersions(e.BinaryPackageVersion, best.BinaryPackageVersion) > 0 {
			best = e
		}
	}
	if best == nil {
		return Binary{}, fmt.Errorf("%s isn't published in Epitech's PPA", pkg)
	}
	return Binary{Name: pkg, Version: best.BinaryPackageVersion, SelfLink: best.SelfLink}, nil
}

// CompareVersions orders the PPA's versions, which are timestamps
// (20261006101948): numerically when both are numbers, else as strings.
func CompareVersions(a, b string) int {
	ai, aerr := strconv.ParseUint(a, 10, 64)
	bi, berr := strconv.ParseUint(b, 10, 64)
	if aerr == nil && berr == nil {
		switch {
		case ai < bi:
			return -1
		case ai > bi:
			return 1
		}
		return 0
	}
	return strings.Compare(a, b)
}

// Latest is the newest published version of a binary package.
func Latest(ctx context.Context, c *netx.Client, pkg string) (Binary, error) {
	q := url.Values{}
	q.Set("ws.op", "getPublishedBinaries")
	q.Set("binary_name", pkg)
	q.Set("distro_arch_series", API()+"/ubuntu/"+Series)
	q.Set("exact_match", "true")
	q.Set("status", "Published")
	b, err := c.Get(ctx, API()+archive+"?"+q.Encode(), 4<<20)
	if err != nil {
		return Binary{}, err
	}
	return ParsePublished(b, pkg)
}

// ParseFiles reads a binaryFileUrls answer (include_meta=true).
func ParseFiles(data []byte) ([]File, error) {
	var files []File
	if err := json.Unmarshal(data, &files); err != nil {
		return nil, fmt.Errorf("Launchpad's file list isn't JSON: %w", err)
	}
	return files, nil
}

// DebFile is the .deb of a published binary with its size and hash.
func DebFile(ctx context.Context, c *netx.Client, bin Binary) (File, error) {
	if bin.SelfLink == "" {
		return File{}, errors.New("no Launchpad link for " + bin.Name)
	}
	link := bin.SelfLink
	// Answers from the 1.0 API link to 1.0, which lacks the hashes.
	link = strings.Replace(link, "/1.0/", "/devel/", 1)
	b, err := c.Get(ctx, link+"?ws.op=binaryFileUrls&include_meta=true", 1<<20)
	if err != nil {
		return File{}, err
	}
	files, err := ParseFiles(b)
	if err != nil {
		return File{}, err
	}
	for _, f := range files {
		if strings.HasSuffix(f.URL, ".deb") {
			if len(f.SHA256) != 64 {
				return File{}, fmt.Errorf("Launchpad gives no SHA-256 for %s", f.URL)
			}
			return f, nil
		}
	}
	return File{}, fmt.Errorf("Launchpad lists no .deb for %s %s", bin.Name, bin.Version)
}
