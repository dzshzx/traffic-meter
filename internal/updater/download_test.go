package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestDownloadFallbackAndReuse(t *testing.T) {
	payload := []byte("traffic-meter-binary-payload-for-test-1234567890")
	wantHash := sha256Hex(payload)
	var hits atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>blocked</html>"))
		case "/bad-hash":
			_, _ = w.Write([]byte("tampered-payload-with-wrong-hash-12345678901234"))
		case "/downgrade":
			http.Redirect(w, r, "http://example.com/file.exe", http.StatusFound)
		case "/ok":
			hits.Add(1)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	asset := &Asset{
		Name:   "TrafficMeter-v0.2.0-windows.exe",
		Size:   int64(len(payload)),
		SHA256: wantHash,
		URLs: []string{
			srv.URL + "/html",
			srv.URL + "/bad-hash",
			srv.URL + "/downgrade",
			srv.URL + "/ok",
		},
	}

	// 预先放一个被篡改的同名缓存文件，验证会重算 SHA-256 并删掉重下。
	cachedPath := filepath.Join(cacheDir, asset.Name)
	if err := os.WriteFile(cachedPath, []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}

	var maxPct int
	gotPath, err := Download(context.Background(), srv.Client(), asset, cacheDir, func(_, _ int64, pct int) {
		if pct > maxPct {
			maxPct = pct
		}
	})
	if err != nil {
		t.Fatalf("Download 失败：%v", err)
	}
	if gotPath != cachedPath {
		t.Fatalf("gotPath = %q, want %q", gotPath, cachedPath)
	}
	if maxPct > 99 {
		t.Fatalf("下载回调百分比不应超过 99%%，实际 %d%%", maxPct)
	}
	if err := VerifyFile(gotPath, wantHash); err != nil {
		t.Fatalf("VerifyFile 失败：%v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("期望命中正确源 1 次，实际 %d", hits.Load())
	}

	// 再次下载应直接复用已校验的缓存，不再发网络请求。
	gotPath2, err := Download(context.Background(), srv.Client(), asset, cacheDir, nil)
	if err != nil || gotPath2 != cachedPath {
		t.Fatalf("缓存复用失败：path=%q, err=%v", gotPath2, err)
	}
	if hits.Load() != 1 {
		t.Fatalf("缓存复用后不应再请求网络，实际请求次数 %d", hits.Load())
	}
}

func TestDownloadRejectsPathTraversal(t *testing.T) {
	asset := &Asset{
		Name:   "../evil.exe",
		Size:   10,
		SHA256: testHashA,
		URLs:   []string{"https://example.com/evil.exe"},
	}
	if _, err := Download(context.Background(), nil, asset, t.TempDir(), nil); err == nil {
		t.Fatal("路径穿越文件名应被拒绝")
	}
}
