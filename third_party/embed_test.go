package thirdparty

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The embedded module and the source bundle are the files NOTICE.md names.
func TestFilesMatchTheNotice(t *testing.T) {
	notice, err := os.ReadFile("NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile("PawnIO.Modules-0.2.10-source.zip")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"IntelMSR.bin": IntelMSR, "source bundle": bundle} {
		sum := sha256.Sum256(data)
		if !strings.Contains(string(notice), "`"+hex.EncodeToString(sum[:])+"`") {
			t.Errorf("%s: SHA-256 %x is not in NOTICE.md", name, sum)
		}
	}
}

func TestWriteNotices(t *testing.T) {
	if err := WriteNotices("  "); err == nil {
		t.Fatal("空白路径应返回错误")
	}
	out := filepath.Join(t.TempDir(), "THIRD-PARTY-NOTICES.txt")
	if err := WriteNotices(out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"# Third-party components",
		"IntelMSR.bin - LGPL-2.1-or-later",
		"GNU LESSER GENERAL PUBLIC LICENSE",
		"github.com/egoist/mygo",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("导出的许可声明缺少 %q", want)
		}
	}
}
