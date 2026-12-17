package filetree

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// ErrTooLarge is returned by ContentHash when a tree exceeds its budget.
var ErrTooLarge = errors.New("too large to hash")

// ContentHash returns a sha256 over what path holds, following path itself if
// it is a symlink. A file hashes its bytes; a directory hashes every entry's
// relative path, kind and content in lexical order, so two trees hash equal
// exactly when they hold the same names and bytes. Symlinks inside a
// directory are hashed by their target string and never followed, so nothing
// outside the tree is read. More than maxBytes of file content or maxEntries
// entries returns ErrTooLarge.
func ContentHash(path string, maxBytes int64, maxEntries int) (string, error) {
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if maxEntries--; maxEntries < 0 { // the root is an entry too
		return "", ErrTooLarge
	}
	w := &walker{h: sha256.New(), root: root, bytes: maxBytes, entries: maxEntries}
	if err := w.visit(root, fs.FileInfoToDirEntry(info)); err != nil {
		return "", err
	}
	return hex.EncodeToString(w.h.Sum(nil)), nil
}

// walker carries the remaining budget. Entries are charged when a directory
// is listed, before they are sorted or visited.
type walker struct {
	h       hash.Hash
	root    string
	bytes   int64
	entries int
}

func (w *walker) visit(p string, d fs.DirEntry) error {
	rel, err := filepath.Rel(w.root, p)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	switch {
	case d.Type()&fs.ModeSymlink != 0:
		target, err := os.Readlink(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(w.h, "l %s\x00%s\x00", rel, target)
	case d.IsDir():
		fmt.Fprintf(w.h, "d %s\x00", rel)
		entries, err := w.list(p)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := w.visit(filepath.Join(p, e.Name()), e); err != nil {
				return err
			}
		}
	case d.Type().IsRegular():
		info, err := d.Info()
		if err != nil {
			return err
		}
		if w.bytes -= info.Size(); w.bytes < 0 {
			return ErrTooLarge
		}
		fmt.Fprintf(w.h, "f %s\x00%d\x00", rel, info.Size())
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w.h, io.LimitReader(f, info.Size()))
		f.Close()
		return err
	default: // devices, pipes, sockets: named, never opened
		fmt.Fprintf(w.h, "o %s\x00", rel)
	}
	return nil
}

// list returns dir's entries sorted by name, reading at most one entry past
// the remaining budget: a huge directory fails without being listed whole.
func (w *walker) list(dir string) ([]fs.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []fs.DirEntry
	for len(entries) <= w.entries {
		// n > 0 always: ReadDir(n <= 0) would read the whole directory.
		batch, err := f.ReadDir(w.entries + 1 - len(entries))
		entries = append(entries, batch...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if len(entries) > w.entries {
		return nil, ErrTooLarge
	}
	w.entries -= len(entries)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}
