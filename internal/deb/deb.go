// Package deb reads files out of a Debian package: an ar archive holding
// data.tar.{zst,xz,gz} (or a plain data.tar). No bsdtar or dpkg needed.
package deb

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

const arMagic = "!<arch>\n"

// Member is one file of the ar archive.
type Member struct {
	Name string
	Data []byte
}

// ErrNotDeb is returned for data that isn't an ar archive.
var ErrNotDeb = errors.New("not a Debian package (no ar header)")

// Members parses the ar archive.
func Members(b []byte) ([]Member, error) {
	if !bytes.HasPrefix(b, []byte(arMagic)) {
		return nil, ErrNotDeb
	}
	var out []Member
	off := len(arMagic)
	for off < len(b) {
		if len(b)-off < 60 {
			if strings.TrimSpace(string(b[off:])) == "" {
				break
			}
			return nil, fmt.Errorf("truncated ar header at %d", off)
		}
		h := b[off : off+60]
		if string(h[58:60]) != "`\n" {
			return nil, fmt.Errorf("bad ar header at %d", off)
		}
		name := strings.TrimRight(strings.TrimSpace(string(h[0:16])), "/")
		size, err := strconv.ParseInt(strings.TrimSpace(string(h[48:58])), 10, 64)
		if err != nil || size < 0 {
			return nil, fmt.Errorf("bad ar member size at %d", off)
		}
		start := off + 60
		end := start + int(size)
		if end > len(b) {
			return nil, fmt.Errorf("ar member %s is truncated", name)
		}
		out = append(out, Member{Name: name, Data: b[start:end]})
		off = end
		if off%2 == 1 {
			off++
		}
	}
	return out, nil
}

// File is a file read from the package's data.
type File struct {
	Data []byte
	Mode int64
}

// Extract returns the regular files of data.tar.* whose paths (without the
// leading "./") are in want. Every wanted path must be there.
func Extract(debData []byte, want ...string) (map[string]File, error) {
	members, err := Members(debData)
	if err != nil {
		return nil, err
	}
	var data *Member
	for i := range members {
		if strings.HasPrefix(members[i].Name, "data.tar") {
			data = &members[i]
			break
		}
	}
	if data == nil {
		return nil, errors.New("no data.tar in the package")
	}
	r, closeFn, err := decompress(data.Name, data.Data)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	wanted := map[string]bool{}
	for _, w := range want {
		wanted[strings.TrimPrefix(w, "./")] = true
	}
	out := map[string]File{}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", data.Name, err)
		}
		name := strings.TrimPrefix(h.Name, "./")
		if !wanted[name] || h.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, 512<<20))
		if err != nil {
			return nil, err
		}
		out[name] = File{Data: b, Mode: h.Mode}
	}
	var missing []string
	for _, w := range want {
		if _, ok := out[strings.TrimPrefix(w, "./")]; !ok {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("not in the package: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func decompress(name string, b []byte) (io.Reader, func(), error) {
	br := bytes.NewReader(b)
	switch {
	case strings.HasSuffix(name, ".zst"):
		d, err := zstd.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return d, d.Close, nil
	case strings.HasSuffix(name, ".xz"):
		x, err := xz.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return x, func() {}, nil
	case strings.HasSuffix(name, ".gz"):
		g, err := gzip.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return g, func() { g.Close() }, nil
	case name == "data.tar":
		return br, func() {}, nil
	}
	return nil, nil, fmt.Errorf("unsupported compression: %s", name)
}

// Names lists the regular files in data.tar.*, for error messages.
func Names(debData []byte) ([]string, error) {
	members, err := Members(debData)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if !strings.HasPrefix(m.Name, "data.tar") {
			continue
		}
		r, closeFn, err := decompress(m.Name, m.Data)
		if err != nil {
			return nil, err
		}
		defer closeFn()
		var names []string
		tr := tar.NewReader(r)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				return names, nil
			}
			if err != nil {
				return names, err
			}
			if h.Typeflag == tar.TypeReg {
				names = append(names, strings.TrimPrefix(h.Name, "./"))
			}
		}
	}
	return nil, errors.New("no data.tar in the package")
}
