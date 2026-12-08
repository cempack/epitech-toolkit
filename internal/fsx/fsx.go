// Package fsx replaces files and directories so that a failure leaves the
// old version in place: new content is written beside the old, checked,
// then renamed over it, and can be rolled back after that.
package fsx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func suffix() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// TempPath is a hidden path beside dst that no glob for dst's extension
// matches (epiclang loads every *.so in its plugin directory).
func TempPath(dst, tag string) string {
	return filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+"."+tag+"-"+suffix())
}

// WriteTemp writes data to a hidden file beside dst and returns its path.
func WriteTemp(dst string, data []byte, mode fs.FileMode) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := TempPath(dst, "new")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// WriteAtomic replaces dst with data through a temporary file and a rename:
// readers see the old file or the new one, never half of one.
func WriteAtomic(dst string, data []byte, mode fs.FileMode) error {
	tmp, err := WriteTemp(dst, data, mode)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Swap is a set of replacements that are committed together and can be
// rolled back until Finish.
type Swap struct {
	items []swapItem
	done  bool
}

type swapItem struct {
	staged, dst, old string
	dir              bool
	hadOld           bool
}

// AddFile stages data to replace the file at dst.
func (s *Swap) AddFile(dst string, data []byte, mode fs.FileMode) error {
	tmp, err := WriteTemp(dst, data, mode)
	if err != nil {
		return err
	}
	s.items = append(s.items, swapItem{staged: tmp, dst: dst})
	return nil
}

// AddStaged registers an already written file or directory (beside dst) to
// replace dst.
func (s *Swap) AddStaged(staged, dst string) error {
	st, err := os.Lstat(staged)
	if err != nil {
		return err
	}
	s.items = append(s.items, swapItem{staged: staged, dst: dst, dir: st.IsDir()})
	return nil
}

// Commit puts every staged file in place. A file is replaced in one rename
// (its old version is kept through a hard link); a directory is moved
// aside, then the new one moved in. On error, what was done is undone.
func (s *Swap) Commit() error {
	for i := range s.items {
		it := &s.items[i]
		if _, err := os.Lstat(it.dst); err == nil {
			it.hadOld = true
			it.old = TempPath(it.dst, "old")
			if it.dir {
				if err := os.Rename(it.dst, it.old); err != nil {
					s.rollback(i)
					return fmt.Errorf("move %s aside: %w", it.dst, err)
				}
			} else if err := os.Link(it.dst, it.old); err != nil {
				// No hard links here (another filesystem): a copy.
				if err := copyFile(it.dst, it.old); err != nil {
					s.rollback(i)
					return fmt.Errorf("keep the old %s: %w", it.dst, err)
				}
			}
		}
		if err := os.Rename(it.staged, it.dst); err != nil {
			s.rollback(i + 1)
			return fmt.Errorf("install %s: %w", it.dst, err)
		}
	}
	return nil
}

// Rollback restores the old versions (after a failed check of the new one).
func (s *Swap) Rollback() error {
	return s.rollback(len(s.items))
}

func (s *Swap) rollback(n int) error {
	var errs []error
	for i := n - 1; i >= 0; i-- {
		it := s.items[i]
		if it.hadOld {
			if it.dir {
				// The new directory may or may not be in place yet.
				if _, err := os.Lstat(it.old); err == nil {
					os.RemoveAll(it.dst)
					if err := os.Rename(it.old, it.dst); err != nil {
						errs = append(errs, err)
					}
				}
			} else if err := os.Rename(it.old, it.dst); err != nil {
				errs = append(errs, err)
			}
		} else {
			os.RemoveAll(it.dst)
		}
	}
	s.Discard()
	return errors.Join(errs...)
}

// Discard removes staged files that were never committed.
func (s *Swap) Discard() {
	for _, it := range s.items {
		if it.staged != "" {
			os.RemoveAll(it.staged)
		}
	}
	s.done = true
}

// Finish drops the old versions: the new ones are good.
func (s *Swap) Finish() {
	for _, it := range s.items {
		if it.old != "" {
			os.RemoveAll(it.old)
		}
	}
	s.done = true
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// CopyTree copies src (a file or a directory) to dst, merging into what dst
// already holds. Symlinks are copied as symlinks.
func CopyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			os.Remove(target)
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			return copyFile(path, target)
		}
		return nil
	})
}

// RotateBackup keeps the last three copies of src as dir/name.1 (newest) to
// name.3, as the bash upgrader did.
func RotateBackup(dir, name, src string) error {
	if _, err := os.Lstat(src); err != nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	base := filepath.Join(dir, name)
	os.RemoveAll(base + ".3")
	for i := 2; i >= 1; i-- {
		from := fmt.Sprintf("%s.%d", base, i)
		if _, err := os.Lstat(from); err == nil {
			if err := os.Rename(from, fmt.Sprintf("%s.%d", base, i+1)); err != nil {
				return err
			}
		}
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return CopyTree(src, base+".1")
	}
	return copyFile(src, base+".1")
}

// SymlinkAtomic makes dst a symlink to target, replacing whatever is there
// in one rename (a running script keeps its open file).
func SymlinkAtomic(target, dst string) error {
	if cur, err := os.Readlink(dst); err == nil && cur == target {
		return nil
	}
	tmp := TempPath(dst, "link")
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ReadStamp is the content of a stamp file in dir, or "".
func ReadStamp(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// WriteStamp records a version in dir/name.
func WriteStamp(dir, name, value string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(dir, name), []byte(value), 0o644)
}
