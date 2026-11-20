package thirdparty

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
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
