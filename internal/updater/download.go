package updater

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	downloadProgressInterval = 250 * time.Millisecond
	downloadCopyBufSize      = 32 * 1024
)

// ProgressFunc 汇报下载进度：downloaded 为已下载字节数，total 为总字节数（未知时 <= 0），
// percent 为百分比（下载阶段最高 99，未知时为 -1）。
type ProgressFunc func(downloaded, total int64, percent int)

// VerifyFile 流式计算 path 文件的 SHA-256，并以常量时间与 wantSHA256 比对。
func VerifyFile(path, wantSHA256 string) error {
	if !isLowerHexSHA256(wantSHA256) {
		return fmt.Errorf("期望的 SHA-256 格式无效：%q", wantSHA256)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(got), []byte(wantSHA256)) != 1 {
		return fmt.Errorf("文件 SHA-256 校验失败：实际 %s，期望 %s", got, wantSHA256)
	}
	return nil
}

// Download 将 asset 下载并校验到 cacheDir 中返回最终文件路径。
// 若缓存目录中已存在同名文件，会先重算 SHA-256，匹配则直接复用，不匹配则删除重下。
// 按 asset.URLs 顺序尝试多源下载：禁止重定向降级到 HTTP，边下载边计算 SHA-256，
// 进度回调按 250ms 节流且下载阶段最高报 99%，写盘校验通过后原子重命名。
func Download(ctx context.Context, client *http.Client, asset *Asset, cacheDir string, onProgress ProgressFunc) (string, error) {
	if asset == nil {
		return "", errors.New("未提供下载资产信息")
	}
	if err := validateAsset(asset); err != nil {
		return "", err
	}
	if err := validateAssetFileName(asset.Name); err != nil {
		return "", err
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("创建更新缓存目录失败：%w", err)
	}
	finalPath := filepath.Join(cacheDir, asset.Name)
	if reused, err := tryReuseCached(finalPath, asset); err != nil {
		return "", err
	} else if reused {
		if onProgress != nil {
			onProgress(asset.Size, asset.Size, 99)
		}
		return finalPath, nil
	}

	hc := downloadHTTPClient(client)
	var errs []string
	for _, rawURL := range asset.URLs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		err := downloadFromURL(ctx, hc, rawURL, asset, finalPath, onProgress)
		if err == nil {
			return finalPath, nil
		}
		errs = append(errs, err.Error())
	}
	if len(errs) == 0 {
		return "", errors.New("没有可用的下载地址")
	}
	return "", fmt.Errorf("全部下载源均失败（共 %d 个）：%s", len(errs), errs[0])
}

func validateAssetFileName(name string) error {
	clean := filepath.Base(name)
	if clean != name || clean == "." || clean == ".." || strings.ContainsAny(name, `/\:`) ||
		strings.Contains(name, "..") || filepath.VolumeName(name) != "" {
		return fmt.Errorf("非法的资产文件名：%q", name)
	}
	return nil
}

const (
	perSourceDownloadWait = 5 * time.Minute
	downloadHeaderWait    = 15 * time.Second
)

func downloadHTTPClient(base *http.Client) *http.Client {
	hc := HTTPSOnlyClient(base, 0)
	if hc.Transport == nil {
		if dt, ok := http.DefaultTransport.(*http.Transport); ok {
			tr := dt.Clone()
			tr.ResponseHeaderTimeout = downloadHeaderWait
			hc.Transport = tr
		}
	}
	return hc
}

func tryReuseCached(path string, asset *Asset) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.IsDir() {
		return false, fmt.Errorf("缓存路径是目录：%s", path)
	}
	if info.Size() == asset.Size && VerifyFile(path, asset.SHA256) == nil {
		return true, nil
	}
	_ = os.Remove(path)
	return false, nil
}

func downloadFromURL(ctx context.Context, client *http.Client, rawURL string, asset *Asset, finalPath string, onProgress ProgressFunc) error {
	if !IsHTTPSURL(rawURL) {
		return fmt.Errorf("下载地址必须使用 HTTPS：%s", rawURL)
	}
	reqCtx, cancel := context.WithTimeout(ctx, perSourceDownloadWait)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", userAgent(""))

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return errors.New("下载源返回了 HTML 页面")
	}
	if resp.ContentLength > 0 && resp.ContentLength != asset.Size {
		return fmt.Errorf("下载源返回大小不符：实际 %d 字节，期望 %d 字节", resp.ContentLength, asset.Size)
	}

	tmpPath := finalPath + ".download"
	_ = os.Remove(tmpPath)
	defer func() { _ = os.Remove(tmpPath) }()
	written, gotHash, err := streamDownloadToTemp(resp.Body, tmpPath, asset.Size, onProgress)
	if err != nil {
		return err
	}
	if written != asset.Size {
		return fmt.Errorf("下载大小不符：实际 %d 字节，期望 %d 字节", written, asset.Size)
	}
	if subtle.ConstantTimeCompare([]byte(gotHash), []byte(asset.SHA256)) != 1 {
		return fmt.Errorf("下载文件 SHA-256 校验失败：实际 %s，期望 %s", gotHash, asset.SHA256)
	}
	_ = os.Remove(finalPath)
	return os.Rename(tmpPath, finalPath)
}

func streamDownloadToTemp(src io.Reader, tmpPath string, total int64, onProgress ProgressFunc) (int64, string, error) {
	f, err := os.Create(tmpPath)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	limited := io.LimitReader(src, total+1)
	written, err := copyWithProgress(f, h, limited, total, onProgress)
	if err != nil {
		_ = f.Close()
		return 0, "", err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return 0, "", err
	}
	if err := f.Close(); err != nil {
		return 0, "", err
	}
	return written, hex.EncodeToString(h.Sum(nil)), nil
}

func copyWithProgress(dst io.Writer, h io.Writer, src io.Reader, total int64, onProgress ProgressFunc) (int64, error) {
	buf := make([]byte, downloadCopyBufSize)
	var written int64
	lastEmit := time.Time{}
	emit := func(force bool) {
		if onProgress == nil {
			return
		}
		now := time.Now()
		if !force && !lastEmit.IsZero() && now.Sub(lastEmit) < downloadProgressInterval {
			return
		}
		lastEmit = now
		onProgress(written, total, downloadPercent(written, total))
	}
	emit(true)
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if _, werr := dst.Write(chunk); werr != nil {
				return written, werr
			}
			_, _ = h.Write(chunk)
			written += int64(n)
			emit(false)
		}
		if rerr == io.EOF {
			emit(true)
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}

func downloadPercent(written, total int64) int {
	if total <= 0 {
		return -1
	}
	pct := int(written * 100 / total)
	if pct < 0 {
		return 0
	}
	if pct > 99 {
		return 99
	}
	return pct
}
