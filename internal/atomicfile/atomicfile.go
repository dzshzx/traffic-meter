// Package atomicfile writes a file so that a crash at any point leaves the
// old version or the new one whole, never a half-written file.
package atomicfile

import (
	"io"
	"os"
	"path/filepath"
)

// Write makes path hold what write writes. It writes to path+".tmp",
// flushes that to disk and renames it over path, creating the folder when
// needed. With backup set, the current file is renamed to backup first, so
// that the previous version stays beside the new one.
func Write(path, backup string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err = write(f); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && backup != "" {
		if _, serr := os.Stat(path); serr == nil {
			err = os.Rename(path, backup)
		}
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
