package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeMirrorsFilteringAndFallback(t *testing.T) {
	payload := []byte("release-windows-exe-bytes")
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])

	okSrv1 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer okSrv1.Close()

	okSrv2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/html/") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>error</html>"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/bad/") {
			_, _ = w.Write([]byte("wrong-payload-bytes-xxxxx"))
			return
		}
		_, _ = w.Write(payload)
	}))
	defer okSrv2.Close()

	// 同一个测试 TLS 证书池通过自定义 RoundTripper 路由到两台本地 TLS 服务，验证不同主机去重与过滤。
	client := &http.Client{
		Transport: multiTLSHandler(map[string]http.RoundTripper{
			okSrv1.Listener.Addr().String(): okSrv1.Client().Transport,
			okSrv2.Listener.Addr().String(): okSrv2.Client().Transport,
		}),
	}

	official := "https://github.com/dzshzx/traffic-meter/releases/download/v0.2.0/TrafficMeter-v0.2.0-windows.exe"
	prefixes := []string{
		okSrv1.URL + "/a",
		okSrv1.URL + "/dup-same-host",
		okSrv2.URL + "/html",
		okSrv2.URL + "/bad",
		okSrv2.URL + "/ok",
		"http://insecure.example.com/",
	}

	urls := probeMirrors(context.Background(), client, official, int64(len(payload)), wantSHA, prefixes, 5)
	if len(urls) != 3 {
		t.Fatalf("期望 2 个不同主机反代 + 1 个官方兜底，实际 %v", urls)
	}
	if urls[len(urls)-1] != official {
		t.Fatalf("末尾应为官方原始地址：%v", urls)
	}

	// 反代全部失败时不阻断，仍保留官方地址兜底。
	fallbackOnly := probeMirrors(context.Background(), client, official, int64(len(payload)), wantSHA, []string{
		okSrv2.URL + "/html",
		okSrv2.URL + "/bad",
	}, 5)
	if len(fallbackOnly) != 1 || fallbackOnly[0] != official {
		t.Fatalf("无可用反代时应仅返回官方兜底：%v", fallbackOnly)
	}
}

type multiTLSHandler map[string]http.RoundTripper

func (m multiTLSHandler) RoundTrip(req *http.Request) (*http.Response, error) {
	if rt, ok := m[req.URL.Host]; ok {
		return rt.RoundTrip(req)
	}
	return http.DefaultTransport.RoundTrip(req)
}

func TestPushManifestBranchCreateAndUpdate(t *testing.T) {
	// 1. 首次创建孤立分支
	calls := fakeGH(t, map[string]string{
		"api repos/o/r/git/blobs":                        "blob1",
		"api repos/o/r/git/trees":                        "tree1",
		"api repos/o/r/git/matching-refs/heads/manifest": "",
		"api repos/o/r/git/commits":                      "commit1",
	})
	if err := pushManifestBranch("o/r", "manifest", "v0.1.0", []byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(*calls, "\n")
	if !strings.Contains(joined, "api repos/o/r/git/refs -f ref=refs/heads/manifest -f sha=commit1") {
		t.Fatalf("首次推送应创建孤立分支引用：\n%s", joined)
	}

	// 2. 更新已有分支
	calls2 := fakeGH(t, map[string]string{
		"api repos/o/r/git/blobs":                        "blob2",
		"api repos/o/r/git/trees":                        "tree2",
		"api repos/o/r/git/matching-refs/heads/manifest": "refs/heads/manifest\tcommit1",
		"api repos/o/r/git/commits":                      "commit2",
	})
	if err := pushManifestBranch("o/r", "manifest", "v0.2.0", []byte(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	joined2 := strings.Join(*calls2, "\n")
	if !strings.Contains(joined2, "api -X PATCH repos/o/r/git/refs/heads/manifest -f sha=commit2") {
		t.Fatalf("更新已有分支应 PATCH 引用：\n%s", joined2)
	}
}
