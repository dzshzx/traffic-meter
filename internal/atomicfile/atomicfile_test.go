package atomicfile

import (
	"crypto/sha256"
	"encoding/hex"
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

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	src1 := filepath.Join(dir, "src1.bin")
	src2 := filepath.Join(dir, "src2.bin")
	src3 := filepath.Join(dir, "src3.bin")
	for path, content := range map[string]string{
		src1: "v1",
		src2: "v2",
		src3: "v3",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	target := filepath.Join(dir, "sub", "app.exe")
	backup := target + ".old"

	// 1. 目标尚不存在时直接写入，不生成备份。
	if err := ReplaceFile(src1, target, backup); err != nil {
		t.Fatal(err)
	}
	if read(t, target) != "v1" {
		t.Fatalf("target = %q, want v1", read(t, target))
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected backup when target did not exist")
	}

	// 2. 替换现存目标时旧内容移作 backup，并覆盖陈旧的 backup。
	if err := os.WriteFile(backup, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(src2, target, backup); err != nil {
		t.Fatal(err)
	}
	if read(t, target) != "v2" || read(t, backup) != "v1" {
		t.Fatalf("after replace: target=%q backup=%q", read(t, target), read(t, backup))
	}

	// 3. 源文件不存在时先在暂存阶段失败，不触碰现有 target 与 backup。
	if err := ReplaceFile(filepath.Join(dir, "missing.bin"), target, backup); err == nil {
		t.Fatal("expected error for missing src")
	}
	if read(t, target) != "v2" || read(t, backup) != "v1" {
		t.Fatalf("failed stage touched files: target=%q backup=%q", read(t, target), read(t, backup))
	}
	if _, err := os.Stat(target + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary file stayed after failure")
	}

	// 4. 带 SHA-256 校验：不匹配时拒绝替换且保留原文件；匹配时正常替换。
	if err := ReplaceFileVerified(src3, target, backup, "0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatal("expected sha256 mismatch error")
	}
	if read(t, target) != "v2" || read(t, backup) != "v1" {
		t.Fatalf("mismatch touched files: target=%q backup=%q", read(t, target), read(t, backup))
	}
	sum3 := sha256.Sum256([]byte("v3"))
	if err := ReplaceFileVerified(src3, target, "", hex.EncodeToString(sum3[:])); err != nil {
		t.Fatal(err)
	}
	if read(t, target) != "v3" {
		t.Fatalf("target = %q, want v3", read(t, target))
	}
}
