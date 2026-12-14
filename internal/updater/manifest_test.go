package updater

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testHashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testHashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func sampleManifest(ver, sha string) Manifest {
	return Manifest{
		SchemaVersion: SchemaVersion,
		Version:       ver,
		Tag:           "v" + ver,
		PublishedAt:   "2026-12-03T08:00:00Z",
		Changelog:     "source_commit: deadbeef\n## 更新\n- **新增** `自更新` 与 [说明](https://example.com)",
		ReleaseURL:    "https://github.com/dzshzx/traffic-meter/releases/tag/v" + ver,
		Assets: ManifestAssets{
			Portable: &Asset{
				Name:   "TrafficMeter-v" + ver + "-windows.exe",
				Size:   1024,
				SHA256: sha,
				URLs: []string{
					"https://mirror.example.com/a.exe",
					"https://mirror.example.com/a.exe",
					"https://github.com/dzshzx/traffic-meter/releases/download/v" + ver + "/TrafficMeter-v" + ver + "-windows.exe",
				},
			},
		},
	}
}

func TestValidateAndParseManifest(t *testing.T) {
	m := sampleManifest("0.2.0", testHashA)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseManifest(raw)
	if err != nil {
		t.Fatalf("ParseManifest 失败：%v", err)
	}
	if len(got.Assets.Portable.URLs) != 2 {
		t.Fatalf("URL 未去重：%v", got.Assets.Portable.URLs)
	}

	// 验证 GitHub Contents API base64 包装格式（含常见每行折行换行符）
	encoded := base64.StdEncoding.EncodeToString(raw)
	mid := len(encoded) / 2
	wrapped, _ := json.Marshal(map[string]string{
		"encoding": "base64",
		"content":  encoded[:mid] + "\n" + encoded[mid:] + "\n",
	})
	if got2, err := ParseManifest(wrapped); err != nil || got2.Version != "0.2.0" {
		t.Fatalf("base64 包装解析失败：%v, %+v", err, got2)
	}
}

func TestValidateManifestRejectsBadFields(t *testing.T) {
	badCases := []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"错误 schemaVersion", func(m *Manifest) { m.SchemaVersion = 2 }},
		{"非法版本", func(m *Manifest) { m.Version = "v0.2.0" }},
		{"开发版本 0.0.0", func(m *Manifest) { m.Version = "0.0.0" }},
		{"缺少 portable", func(m *Manifest) { m.Assets.Portable = nil }},
		{"大小为 0", func(m *Manifest) { m.Assets.Portable.Size = 0 }},
		{"大写 SHA256", func(m *Manifest) { m.Assets.Portable.SHA256 = strings.ToUpper(testHashA) }},
		{"非 HTTPS 地址", func(m *Manifest) { m.Assets.Portable.URLs = []string{"http://example.com/a.exe"} }},
		{"空地址列表", func(m *Manifest) { m.Assets.Portable.URLs = nil }},
	}
	for _, tc := range badCases {
		m := sampleManifest("0.2.0", testHashA)
		tc.mutate(&m)
		if err := ValidateManifest(&m); err == nil {
			t.Errorf("%s：期望校验失败", tc.name)
		}
	}
}

func TestFetchManifestPrecedenceAndConflict(t *testing.T) {
	mOld := sampleManifest("0.2.0", testHashA)
	mNew := sampleManifest("0.3.0", testHashB)
	mConflict := sampleManifest("0.3.0", testHashA)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("_t") == "" {
			http.Error(w, "missing cache buster", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Cache-Control") != "no-cache" {
			http.Error(w, "missing no-cache", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/auth-ok":
			_ = json.NewEncoder(w).Encode(mOld)
		case "/auth-fail":
			http.Error(w, "rate limit", http.StatusForbidden)
		case "/mirror-old":
			_ = json.NewEncoder(w).Encode(mOld)
		case "/mirror-new":
			_ = json.NewEncoder(w).Encode(mNew)
		case "/mirror-conflict":
			_ = json.NewEncoder(w).Encode(mConflict)
		case "/downgrade":
			http.Redirect(w, r, "http://example.com/update.json", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 1. 权威源优先于镜像
	got, err := FetchManifest(context.Background(), srv.Client(), "0.1.0", []ManifestSource{
		{URL: srv.URL + "/auth-ok?ref=update-manifest", Authoritative: true},
		{URL: srv.URL + "/mirror-new"},
	})
	if err != nil || got.Version != "0.2.0" {
		t.Fatalf("权威源应优先：got=%+v, err=%v", got, err)
	}

	// 2. 权威源失败时选合法镜像最高版本
	got, err = FetchManifest(context.Background(), srv.Client(), "0.1.0", []ManifestSource{
		{URL: srv.URL + "/auth-fail", Authoritative: true},
		{URL: srv.URL + "/mirror-old"},
		{URL: srv.URL + "/mirror-new"},
	})
	if err != nil || got.Version != "0.3.0" {
		t.Fatalf("权威源失败应取最高镜像版本：got=%+v, err=%v", got, err)
	}

	// 3. 镜像同版本出现不同 SHA-256 判冲突拒绝
	_, err = FetchManifest(context.Background(), srv.Client(), "0.1.0", []ManifestSource{
		{URL: srv.URL + "/auth-fail", Authoritative: true},
		{URL: srv.URL + "/mirror-new"},
		{URL: srv.URL + "/mirror-conflict"},
	})
	if err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("同版本 SHA-256 冲突应报错：%v", err)
	}

	// 4. 重定向降级 HTTP 应被拒绝
	_, err = FetchManifest(context.Background(), srv.Client(), "0.1.0", []ManifestSource{
		{URL: srv.URL + "/downgrade"},
	})
	if err == nil {
		t.Fatal("降级 HTTP 重定向应被拒绝")
	}
}

func TestFetchManifestAuthoritativeEarlyCancel(t *testing.T) {
	mAuth := sampleManifest("0.2.0", testHashA)
	mirrorStarted := make(chan struct{})
	mirrorCanceled := make(chan struct{}, 1)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth-ok":
			// 等镜像端收到请求，避免客户端在请求到达前就已成功取消。
			select {
			case <-mirrorStarted:
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(mAuth)
		case "/mirror-hang":
			close(mirrorStarted)
			<-r.Context().Done()
			mirrorCanceled <- struct{}{}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	got, err := FetchManifest(ctx, srv.Client(), "0.1.0", []ManifestSource{
		{URL: srv.URL + "/auth-ok", Authoritative: true},
		{URL: srv.URL + "/mirror-hang"},
	})
	if err != nil || got.Version != "0.2.0" {
		t.Fatalf("权威源早退结果异常：got=%+v, err=%v", got, err)
	}
	select {
	case <-mirrorCanceled:
	case <-ctx.Done():
	}
	if ctx.Err() != nil {
		t.Fatal("未在父上下文到期前返回权威源结果并取消镜像请求")
	}
}

func TestFormatPublishedAtAndCleanChangelog(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	if got := FormatPublishedAt("2026-12-03T08:00:00Z", shanghai); got != "2026-12-03 16:00" {
		t.Fatalf("FormatPublishedAt = %q, want %q", got, "2026-12-03 16:00")
	}
	if got := FormatPublishedAt("2026-12-03T08:00:00", shanghai); got != "" {
		t.Fatalf("缺少时区应返回空，实际 %q", got)
	}

	cleaned := CleanChangelog("source_commit: abc123\r\n## 更新内容\r\n- **新增** `自更新` 与 [链接](https://example.com)\r\n\r\n\r\n* 修复细节\r\n")
	want := "更新内容\n• 新增 自更新 与 链接\n\n• 修复细节"
	if cleaned != want {
		t.Fatalf("CleanChangelog =\n%q\nwant:\n%q", cleaned, want)
	}
}
