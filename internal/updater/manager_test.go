package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func waitEvent[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("等待更新状态机回调超时")
		var zero T
		return zero
	}
}

func TestManagerAutoCheckSkipsDevAndRunsOnce(t *testing.T) {
	var calls atomic.Int32
	dev := NewManager(Options{
		CurrentVersion: "0.0.0",
		Fetch: func(context.Context) (*Manifest, error) {
			calls.Add(1)
			m := sampleManifest("0.2.0", testHashA)
			return &m, nil
		},
	})
	defer dev.Close()
	dev.CheckAuto()
	if calls.Load() != 0 {
		t.Fatalf("开发版 0.0.0 不应触发自动检查，实际调用 %d 次", calls.Load())
	}

	done := make(chan CheckResult, 2)
	mgr := NewManager(Options{
		CurrentVersion: "0.1.0",
		Fetch: func(context.Context) (*Manifest, error) {
			calls.Add(1)
			m := sampleManifest("0.2.0", testHashA)
			return &m, nil
		},
		OnCheckDone: func(r CheckResult) { done <- r },
	})
	defer mgr.Close()

	mgr.CheckAuto()
	res := waitEvent(t, done)
	if res.Manual || !res.HasUpdate || res.Manifest.Version != "0.2.0" {
		t.Fatalf("自动检查结果异常：%+v", res)
	}
	// 每进程仅自动检查一次。
	mgr.CheckAuto()
	if calls.Load() != 1 {
		t.Fatalf("自动检查每进程应只执行一次，实际 %d", calls.Load())
	}
}

func TestManagerSharedInFlightAndSkipBypass(t *testing.T) {
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	done := make(chan CheckResult, 4)
	var fetchCalls atomic.Int32
	skipped := "0.2.0"

	mgr := NewManager(Options{
		CurrentVersion: "0.1.0",
		SkippedVersion: func() string { return skipped },
		SetSkippedVersion: func(v string) {
			skipped = v
		},
		Fetch: func(context.Context) (*Manifest, error) {
			fetchCalls.Add(1)
			started <- struct{}{}
			<-gate
			m := sampleManifest("0.2.0", testHashA)
			return &m, nil
		},
		OnCheckDone: func(r CheckResult) { done <- r },
	})
	defer mgr.Close()

	// 自动检查开始后立即触发手动检查，应共用同一网络请求并绕过 SkippedVersion。
	mgr.CheckAuto()
	waitEvent(t, started)
	mgr.CheckManual()
	close(gate)

	res := waitEvent(t, done)
	if fetchCalls.Load() != 1 {
		t.Fatalf("进行中的自动与手动检查应共用会话，实际发了 %d 次请求", fetchCalls.Load())
	}
	if !res.Manual || !res.HasUpdate {
		t.Fatalf("手动检查应绕过 SkippedVersion 并报有更新：%+v", res)
	}

	// 点击跳过后回到 Idle，并写回跳过版本。
	skipped = ""
	mgr.Skip()
	if skipped != "0.2.0" || mgr.Snapshot().Available {
		t.Fatalf("Skip 状态异常：skipped=%q, snap=%+v", skipped, mgr.Snapshot())
	}
}

func TestManagerDownloadVerifyAndInstall(t *testing.T) {
	payload := []byte("verified-release-binary")
	hash := sha256Hex(payload)
	cacheDir := t.TempDir()
	binPath := filepath.Join(cacheDir, "TrafficMeter-v0.2.0-windows.exe")
	if err := os.WriteFile(binPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	checkDone := make(chan CheckResult, 1)
	installed := make(chan struct{}, 1)
	var applyCalled atomic.Int32

	mgr := NewManager(Options{
		CurrentVersion: "0.1.0",
		CacheDir:       cacheDir,
		Fetch: func(context.Context) (*Manifest, error) {
			m := sampleManifest("0.2.0", hash)
			m.Assets.Portable.Size = int64(len(payload))
			return &m, nil
		},
		Download: func(_ context.Context, _ *Asset, _ string, onProgress ProgressFunc) (string, error) {
			onProgress(int64(len(payload)), int64(len(payload)), 99)
			return binPath, nil
		},
		Apply: func(path, sha string) error {
			if path != binPath || sha != hash {
				return errors.New("参数不符")
			}
			applyCalled.Add(1)
			return nil
		},
		OnCheckDone: func(r CheckResult) { checkDone <- r },
		OnInstalled: func() { installed <- struct{}{} },
	})
	defer mgr.Close()

	mgr.CheckManual()
	waitEvent(t, checkDone)

	mgr.StartDownloadAndInstall()
	waitEvent(t, installed)
	if applyCalled.Load() != 1 {
		t.Fatalf("期望调用 Apply 1 次，实际 %d", applyCalled.Load())
	}
}

func TestManagerReverifiesBeforeApply(t *testing.T) {
	cacheDir := t.TempDir()
	badFile := filepath.Join(cacheDir, "tampered.exe")
	if err := os.WriteFile(badFile, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}

	checkDone := make(chan CheckResult, 1)
	errState := make(chan Snapshot, 4)
	var applyCalled atomic.Int32

	mgr := NewManager(Options{
		CurrentVersion: "0.1.0",
		CacheDir:       cacheDir,
		Fetch: func(context.Context) (*Manifest, error) {
			m := sampleManifest("0.2.0", testHashA)
			return &m, nil
		},
		Download: func(context.Context, *Asset, string, ProgressFunc) (string, error) {
			return badFile, nil
		},
		Apply: func(string, string) error {
			applyCalled.Add(1)
			return nil
		},
		OnCheckDone: func(r CheckResult) { checkDone <- r },
		OnChange: func(s Snapshot) {
			if s.State == StateError {
				errState <- s
			}
		},
	})
	defer mgr.Close()

	mgr.CheckManual()
	waitEvent(t, checkDone)

	mgr.StartDownloadAndInstall()
	snap := waitEvent(t, errState)
	if applyCalled.Load() != 0 {
		t.Fatal("安装前 SHA-256 校验失败后绝不应调用 Apply")
	}
	if snap.ErrorText == "" {
		t.Fatal("校验失败应包含错误信息")
	}
	if _, err := os.Stat(badFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("校验失败的坏文件应被删除：%v", err)
	}
}
