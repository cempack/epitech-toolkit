// Package debtest builds .deb packages for tests.
package debtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// Build makes a .deb: an ar archive with debian-binary, control.tar.<ext>
// and data.tar.<ext> holding files.
func Build(t testing.TB, ext string, files map[string]string) []byte {
	t.Helper()
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	tw.WriteHeader(&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: "./usr/", Typeflag: tar.TypeDir, Mode: 0o755})
	for name, content := range files {
		tw.WriteHeader(&tar.Header{Name: "./" + name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(content))})
		tw.Write([]byte(content))
	}
	tw.Close()
	var data bytes.Buffer
	switch ext {
	case ".zst":
		zw, _ := zstd.NewWriter(&data)
		zw.Write(tarBuf.Bytes())
		zw.Close()
	case ".xz":
		xw, _ := xz.NewWriter(&data)
		xw.Write(tarBuf.Bytes())
		xw.Close()
	case ".gz":
		gw := gzip.NewWriter(&data)
		gw.Write(tarBuf.Bytes())
		gw.Close()
	default:
		data = tarBuf
	}
	var out bytes.Buffer
	out.WriteString("!<arch>\n")
	member := func(name string, b []byte) {
		fmt.Fprintf(&out, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, 0, 0, 0, "100644", len(b))
		out.Write(b)
		if len(b)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	member("debian-binary", []byte("2.0\n"))
	member("control.tar"+ext, []byte("x"))
	member("data.tar"+ext, data.Bytes())
	return out.Bytes()
}
