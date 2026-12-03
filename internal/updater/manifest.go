package updater

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// SchemaVersion 是当前客户端支持的更新清单协议版本。
	SchemaVersion = 1

	manifestTimeout  = 10 * time.Second
	maxManifestBytes = 1 << 20 // 1 MiB
)

// Manifest 表示发布在 update-manifest 分支的更新清单（update.json）。
type Manifest struct {
	SchemaVersion int            `json:"schemaVersion"`
	Version       string         `json:"version"`
	Tag           string         `json:"tag"`
	PublishedAt   string         `json:"publishedAt"`
	Changelog     string         `json:"changelog"`
	ReleaseURL    string         `json:"releaseUrl"`
	Assets        ManifestAssets `json:"assets"`
}

// ManifestAssets 列出当前版本可下载的安装包资产。
type ManifestAssets struct {
	Portable *Asset `json:"portable,omitempty"`
}

// Asset 描述单个可下载文件及其校验信息与候选地址列表。
type Asset struct {
	Name   string   `json:"name"`
	Size   int64    `json:"size"`
	SHA256 string   `json:"sha256"`
	URLs   []string `json:"urls"`
}

// ManifestSource 描述一个更新清单元数据来源。
type ManifestSource struct {
	URL           string
	Authoritative bool
}

// DefaultManifestSources 是默认的 6 个 HTTPS 更新清单来源（全部指向独立的 update-manifest 分支）：
// 第 1 个为 GitHub Contents API 权威源，其余为官方兜底与多 CDN 镜像。
var DefaultManifestSources = []ManifestSource{
	{URL: "https://api.github.com/repos/dzshzx/traffic-meter/contents/update.json?ref=update-manifest", Authoritative: true},
	{URL: "https://raw.githubusercontent.com/dzshzx/traffic-meter/update-manifest/update.json"},
	{URL: "https://cdn.jsdelivr.net/gh/dzshzx/traffic-meter@update-manifest/update.json"},
	{URL: "https://fastly.jsdelivr.net/gh/dzshzx/traffic-meter@update-manifest/update.json"},
	{URL: "https://gcore.jsdelivr.net/gh/dzshzx/traffic-meter@update-manifest/update.json"},
	{URL: "https://cdn.statically.io/gh/dzshzx/traffic-meter/update-manifest/update.json"},
}

// ValidateManifest 校验更新清单结构与字段安全性，并对资产 URL 执行去重。
func ValidateManifest(m *Manifest) error {
	if m == nil {
		return errors.New("更新清单为空")
	}
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("不支持的更新清单版本 %d", m.SchemaVersion)
	}
	v, err := ParseVersion(m.Version)
	if err != nil || v.IsDev() || v.String() != m.Version {
		return fmt.Errorf("更新清单版本号无效：%q", m.Version)
	}
	if m.Assets.Portable == nil {
		return errors.New("更新清单缺少便携版资产定义")
	}
	return validateAsset(m.Assets.Portable)
}

func validateAsset(a *Asset) error {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		return errors.New("资产文件名为空")
	}
	if err := validateAssetFileName(name); err != nil {
		return err
	}
	a.Name = name
	if a.Size <= 0 {
		return fmt.Errorf("资产大小无效：%d", a.Size)
	}
	if !isLowerHexSHA256(a.SHA256) {
		return fmt.Errorf("资产 SHA-256 格式无效：%q", a.SHA256)
	}
	urls, err := sanitizeHTTPSURLs(a.URLs)
	if err != nil {
		return err
	}
	a.URLs = urls
	return nil
}

func sanitizeHTTPSURLs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("资产下载地址列表为空")
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		u := strings.TrimSpace(item)
		if !IsHTTPSURL(u) {
			return nil, fmt.Errorf("下载地址必须使用 HTTPS：%q", item)
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	if len(out) == 0 {
		return nil, errors.New("资产下载地址列表为空")
	}
	return out, nil
}

// IsHTTPSURL 报告 raw 是否为包含主机名的合法 HTTPS 地址。
func IsHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != ""
}

func isLowerHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ParseManifest 解析更新清单 JSON，同时兼容 GitHub Contents API 返回的 base64 包装格式。
func ParseManifest(data []byte) (*Manifest, error) {
	payload, err := unwrapGitHubContents(data)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(payload, &m); err != nil {
		return nil, fmt.Errorf("解析更新清单失败：%w", err)
	}
	if err := ValidateManifest(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func unwrapGitHubContents(data []byte) ([]byte, error) {
	var probe struct {
		SchemaVersion int    `json:"schemaVersion"`
		Encoding      string `json:"encoding"`
		Content       string `json:"content"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("解析更新清单失败：%w", err)
	}
	if probe.SchemaVersion == 0 && strings.EqualFold(probe.Encoding, "base64") && probe.Content != "" {
		clean := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, probe.Content)
		decoded, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			return nil, fmt.Errorf("解码 GitHub 清单内容失败：%w", err)
		}
		return decoded, nil
	}
	return data, nil
}

type sourceResult struct {
	source   ManifestSource
	manifest *Manifest
	err      error
}

// FetchManifest 并发拉取多个更新清单源：权威源优先，权威源全部完成且有有效结果时立即取消
// 其余未完成的镜像请求并返回；权威源全部失败时选取合法镜像中的最高版本；
// 同版本出现不同 SHA-256 时判定为冲突并拒绝。
func FetchManifest(ctx context.Context, client *http.Client, currentVersion string, sources []ManifestSource) (*Manifest, error) {
	if len(sources) == 0 {
		sources = DefaultManifestSources
	}
	ctx, cancel := context.WithTimeout(ctx, manifestTimeout)
	defer cancel()

	hc := HTTPSOnlyClient(client, manifestTimeout)
	ch := make(chan sourceResult, len(sources))
	authTotal := 0
	for _, src := range sources {
		if src.Authoritative {
			authTotal++
		}
		go func(s ManifestSource) {
			m, err := fetchOneManifest(ctx, hc, currentVersion, s)
			ch <- sourceResult{source: s, manifest: m, err: err}
		}(src)
	}

	var auth, mirrors []*Manifest
	var errs []string
	authDone := 0
	for range len(sources) {
		r := <-ch
		if r.source.Authoritative {
			authDone++
		}
		if r.err != nil {
			errs = append(errs, r.err.Error())
		} else if r.source.Authoritative {
			auth = append(auth, r.manifest)
		} else {
			mirrors = append(mirrors, r.manifest)
		}
		if authTotal > 0 && authDone == authTotal && len(auth) > 0 {
			cancel()
			return pickHighestVerified(auth)
		}
	}
	return selectManifest(auth, mirrors, errs)
}

func fetchOneManifest(ctx context.Context, client *http.Client, currentVersion string, src ManifestSource) (*Manifest, error) {
	reqURL, err := appendCacheBuster(src.URL, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	if !IsHTTPSURL(reqURL) {
		return nil, fmt.Errorf("更新源必须使用 HTTPS：%s", src.URL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", userAgent(currentVersion))
	if parsed, perr := url.Parse(src.URL); perr == nil && strings.EqualFold(parsed.Host, "api.github.com") {
		req.Header.Set("Accept", "application/vnd.github.raw+json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxManifestBytes {
		return nil, errors.New("更新清单超过 1 MiB 大小上限")
	}
	return ParseManifest(raw)
}

func appendCacheBuster(rawURL string, unixSec int64) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("_t", strconv.FormatInt(unixSec, 10))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func selectManifest(auth, mirrors []*Manifest, errs []string) (*Manifest, error) {
	if len(auth) > 0 {
		return pickHighestVerified(auth)
	}
	if len(mirrors) > 0 {
		return pickHighestVerified(mirrors)
	}
	if len(errs) == 0 {
		return nil, errors.New("未配置任何更新源")
	}
	return nil, fmt.Errorf("无法获取更新信息（已尝试 %d 个来源）：%s", len(errs), errs[0])
}

func pickHighestVerified(candidates []*Manifest) (*Manifest, error) {
	hashes := make(map[string]string, len(candidates))
	var best *Manifest
	var bestVer Semver
	for _, m := range candidates {
		sha := m.Assets.Portable.SHA256
		if prev, ok := hashes[m.Version]; ok && prev != sha {
			return nil, fmt.Errorf("更新清单冲突：版本 %s 出现不一致的 SHA-256", m.Version)
		}
		hashes[m.Version] = sha
		ver, err := ParseVersion(m.Version)
		if err != nil {
			continue
		}
		if best == nil || ver.Compare(bestVer) > 0 {
			best, bestVer = m, ver
		}
	}
	if best == nil {
		return nil, errors.New("未找到有效的更新清单")
	}
	return best, nil
}

// HTTPSOnlyClient 基于 base 复制一个禁止重定向降级到非 HTTPS 且限制重定向次数的客户端；
// 当 timeout > 0 时将客户端超时上限收敛到 timeout。
func HTTPSOnlyClient(base *http.Client, timeout time.Duration) *http.Client {
	var c http.Client
	if base != nil {
		c = *base
	}
	if timeout > 0 && (c.Timeout == 0 || c.Timeout > timeout) {
		c.Timeout = timeout
	}
	prevRedirect := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !strings.EqualFold(req.URL.Scheme, "https") {
			return fmt.Errorf("禁止重定向降级到非 HTTPS 地址：%s", req.URL.Scheme)
		}
		if len(via) >= 10 {
			return errors.New("重定向次数过多")
		}
		if prevRedirect != nil {
			return prevRedirect(req, via)
		}
		return nil
	}
	return &c
}

func userAgent(ver string) string {
	v := strings.TrimSpace(ver)
	if v == "" {
		v = "0.0.0"
	}
	return "TrafficMeter/" + v
}

// FormatPublishedAt 严格解析带时区的 RFC3339 时间，并转换为目标时区的 "2006-01-02 15:04" 格式。
// 输入非法时返回空字符串。
func FormatPublishedAt(raw string, loc *time.Location) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	if loc == nil {
		loc = time.Local
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

var (
	mdLinkPattern = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	mdBoldPattern = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	mdCodePattern = regexp.MustCompile("`([^`]+)`")
)

// CleanChangelog 清理发布说明中的 source_commit 行与常见 Markdown 装饰符号，转为简洁文本。
func CleanChangelog(raw string) string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(lines))
	prevBlank := true
	for _, line := range lines {
		cleaned, skip := cleanChangelogLine(line)
		if skip {
			continue
		}
		if cleaned == "" {
			if !prevBlank {
				out = append(out, "")
				prevBlank = true
			}
			continue
		}
		out = append(out, cleaned)
		prevBlank = false
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

func cleanChangelogLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "source_commit:") {
		return "", true
	}
	trimmed = strings.TrimLeft(trimmed, "#")
	trimmed = strings.TrimSpace(trimmed)
	for _, prefix := range []string{"- ", "* ", "+ "} {
		if after, ok := strings.CutPrefix(trimmed, prefix); ok {
			trimmed = "• " + strings.TrimSpace(after)
			break
		}
	}
	trimmed = mdLinkPattern.ReplaceAllString(trimmed, "$1")
	trimmed = mdBoldPattern.ReplaceAllString(trimmed, "$1$2")
	trimmed = mdCodePattern.ReplaceAllString(trimmed, "$1")
	trimmed = strings.TrimSpace(trimmed)
	return trimmed, trimmed == ""
}

// cloneManifest 返回清单的浅拷贝（同时复制 Asset 与 URLs 切片），避免外部修改内部状态。
func cloneManifest(m *Manifest) *Manifest {
	if m == nil {
		return nil
	}
	cp := *m
	if m.Assets.Portable != nil {
		a := *m.Assets.Portable
		a.URLs = slices.Clone(a.URLs)
		cp.Assets.Portable = &a
	}
	return &cp
}
