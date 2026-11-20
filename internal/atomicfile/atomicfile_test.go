package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func text(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "f.txt")
	backup := path + ".bak"
	if err := Write(path, backup, text("one")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a backup of nothing")
	}
	if err := Write(path, backup, text("two")); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "two" || read(t, backup) != "one" {
		t.Fatal("not replaced with a backup")
	}
	if err := Write(path, "", text("three")); err != nil || read(t, backup) != "one" {
		t.Fatal("no backup asked, but the backup changed")
	}
	failed := errors.New("failed")
	if err := Write(path, backup, func(io.Writer) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("err %v", err)
	}
	if read(t, path) != "three" || read(t, backup) != "one" {
		t.Fatal("a failed write touched the files")
	}
	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the temporary file stayed")
	}
}
