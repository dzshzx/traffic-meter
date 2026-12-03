package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dzshzx/traffic-meter/internal/updater"
)

const (
	defaultManifestBranch = "update-manifest"
	defaultMaxMirrors     = 5
	mirrorProbeTimeout    = 25 * time.Second
)

// defaultProxyPrefixes 是发布清单时并发实测的 GitHub Release 第三方反代候选池。
var defaultProxyPrefixes = []string{
	"https://gh-proxy.com/",
	"https://ghfast.top/",
	"https://ghproxy.net/",
	"https://gh.llkk.cc/",
	"https://mirror.ghproxy.com/",
	"https://ghps.cc/",
	"https://hub.gitmirror.com/",
	"https://gh.ddlc.top/",
	"https://cf.ghproxy.cc/",
	"https://github.moeyy.xyz/",
}

// runManifest 实测反代池、生成并校验 update.json，非 dry-run 时原子推送到 update-manifest 孤立分支。
func runManifest(args []string) error {
	fs := flag.NewFlagSet("manifest", flag.ContinueOnError)
	version := fs.String("version", "", "release version X.Y.Z")
	assets := fs.String("assets", "", "the directory package wrote")
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/repo")
	outPath := fs.String("out", "", "optional path to write update.json")
	branch := fs.String("branch", defaultManifestBranch, "orphan branch to store update.json")
	dryRun := fs.Bool("dry-run", false, "do not probe live release or push manifest branch")
	if err := parse(fs, args, "version", "assets", "repo"); err != nil {
		return err
	}

	assetName := portableAsset(*version)
	assetPath := filepath.Join(*assets, assetName)
	info, err := os.Stat(assetPath)
	if err != nil {
		return err
	}
	sha, err := fileHash(assetPath)
	if err != nil {
		return err
	}

	tag := "v" + *version
	officialURL := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", *repo, tag, assetName)
	publishedAt := time.Now().UTC().Format(time.RFC3339)
	changelog := ""
	releaseURL := fmt.Sprintf("https://github.com/%s/releases/tag/%s", *repo, tag)

	urls := []string{officialURL}
	if !*dryRun {
		meta, merr := fetchReleaseMeta(*repo, tag)
		if merr != nil {
			return fmt.Errorf("fetch release metadata for %s: %w", tag, merr)
		}
		if meta.PublishedAt != "" {
			publishedAt = meta.PublishedAt
		}
		if meta.HTMLURL != "" {
			releaseURL = meta.HTMLURL
		}
		changelog = meta.Body
		urls = probeMirrors(context.Background(), nil, officialURL, info.Size(), sha, defaultProxyPrefixes, defaultMaxMirrors)
	}

	manifest, err := buildManifest(*version, publishedAt, changelog, releaseURL, assetName, info.Size(), sha, urls)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *outPath != "" {
		if err := os.WriteFile(*outPath, data, 0o644); err != nil {
			return err
		}
	}
	if *dryRun {
		fmt.Printf("dry-run manifest for %s (%d urls)\n", tag, len(manifest.Assets.Portable.URLs))
		return nil
	}
	return pushManifestBranch(*repo, *branch, tag, data)
}

type releaseMeta struct {
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
}

func fetchReleaseMeta(repo, tag string) (releaseMeta, error) {
	out, err := gh("api", "repos/"+repo+"/releases/tags/"+tag)
	if err != nil {
		return releaseMeta{}, err
	}
	var meta releaseMeta
	if err := json.Unmarshal([]byte(out), &meta); err != nil {
		return releaseMeta{}, err
	}
	return meta, nil
}

func buildManifest(version, publishedAt, changelog, releaseURL, assetName string, size int64, sha string, urls []string) (*updater.Manifest, error) {
	m := &updater.Manifest{
		SchemaVersion: updater.SchemaVersion,
		Version:       version,
		Tag:           "v" + version,
		PublishedAt:   publishedAt,
		Changelog:     changelog,
		ReleaseURL:    releaseURL,
		Assets: updater.ManifestAssets{
			Portable: &updater.Asset{
				Name:   assetName,
				Size:   size,
				SHA256: sha,
				URLs:   urls,
			},
		},
	}
	if err := updater.ValidateManifest(m); err != nil {
		return nil, err
	}
	return m, nil
}

type mirrorProbeResult struct {
	url     string
	host    string
	elapsed time.Duration
	ok      bool
	err     error
}

// probeMirrors 并发实测第三方反代池：仅保留通过 HTTPS、HTTP 2xx、非 HTML、完整下载且 SHA-256 一致的源；
// 按耗时取前 maxMirrors 个不同主机，末尾始终附带官方原始下载地址兜底。不足 maxMirrors 不阻断发版。
func probeMirrors(ctx context.Context, client *http.Client, officialURL string, wantSize int64, wantSHA string, prefixes []string, maxMirrors int) []string {
	hc := updater.HTTPSOnlyClient(client, mirrorProbeTimeout)
	results := make([]mirrorProbeResult, len(prefixes))
	var wg sync.WaitGroup
	for i, prefix := range prefixes {
		wg.Add(1)
		go func(idx int, pfx string) {
			defer wg.Done()
			candidate := strings.TrimRight(pfx, "/") + "/" + officialURL
			results[idx] = probeOneMirror(ctx, hc, candidate, wantSize, wantSHA)
		}(i, prefix)
	}
	wg.Wait()

	var passed []mirrorProbeResult
	for _, r := range results {
		if r.ok {
			passed = append(passed, r)
		} else if r.err != nil {
			fmt.Fprintf(os.Stderr, "mirror skipped (%s): %v\n", r.url, r.err)
		}
	}
	sort.Slice(passed, func(i, j int) bool { return passed[i].elapsed < passed[j].elapsed })

	seenHost := map[string]struct{}{}
	out := make([]string, 0, maxMirrors+1)
	for _, r := range passed {
		if len(out) >= maxMirrors {
			break
		}
		if _, dup := seenHost[r.host]; dup {
			continue
		}
		seenHost[r.host] = struct{}{}
		out = append(out, r.url)
	}
	if len(out) < maxMirrors {
		fmt.Fprintf(os.Stderr, "mirror pool yielded %d/%d verified mirrors; falling back to official URL\n", len(out), maxMirrors)
	}
	if !slices.Contains(out, officialURL) {
		out = append(out, officialURL)
	}
	return out
}

func probeOneMirror(ctx context.Context, client *http.Client, candidate string, wantSize int64, wantSHA string) mirrorProbeResult {
	res := mirrorProbeResult{url: candidate}
	if !updater.IsHTTPSURL(candidate) {
		res.err = errors.New("invalid https url")
		return res
	}

	pctx, cancel := context.WithTimeout(ctx, mirrorProbeTimeout)
	defer cancel()
	start := time.Now()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, candidate, nil)
	if err != nil {
		res.err = err
		return res
	}
	res.host = strings.ToLower(req.URL.Host)
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "TrafficMeter-Release/1")

	resp, err := client.Do(req)
	if err != nil {
		res.err = err
		return res
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		res.err = fmt.Errorf("HTTP %d", resp.StatusCode)
		return res
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		res.err = errors.New("returned html")
		return res
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(resp.Body, wantSize+1))
	if err != nil {
		res.err = err
		return res
	}
	if n != wantSize {
		res.err = fmt.Errorf("size %d != %d", n, wantSize)
		return res
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(gotSHA), []byte(wantSHA)) != 1 {
		res.err = errors.New("sha256 mismatch")
		return res
	}
	res.elapsed = time.Since(start)
	res.ok = true
	return res
}

// pushManifestBranch 通过 GitHub Git Data API 将 update.json 原子提交到孤立分支 branch（不触碰 master）。
func pushManifestBranch(repo, branch, tag string, data []byte) error {
	api := "repos/" + repo
	blobSHA, err := ghPostJSON(api+"/git/blobs", map[string]string{
		"content":  base64.StdEncoding.EncodeToString(data),
		"encoding": "base64",
	})
	if err != nil {
		return err
	}
	treeSHA, err := ghPostJSON(api+"/git/trees", map[string]any{
		"tree": []map[string]string{{
			"path": "update.json",
			"mode": "100644",
			"type": "blob",
			"sha":  blobSHA,
		}},
	})
	if err != nil {
		return err
	}

	parentSHA, exists, err := findBranchHead(api, branch)
	if err != nil {
		return err
	}
	commitPayload := map[string]any{
		"message": "Update manifest for " + tag,
		"tree":    treeSHA,
	}
	if exists {
		commitPayload["parents"] = []string{parentSHA}
	}
	commitSHA, err := ghPostJSON(api+"/git/commits", commitPayload)
	if err != nil {
		return err
	}
	if exists {
		_, err = gh("api", "-X", "PATCH", api+"/git/refs/heads/"+branch, "-f", "sha="+commitSHA, "--silent")
		return err
	}
	_, err = gh("api", api+"/git/refs", "-f", "ref=refs/heads/"+branch, "-f", "sha="+commitSHA, "--silent")
	return err
}

func ghPostJSON(endpoint string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return ghWithInput(body, "api", endpoint, "--input", "-", "--jq", ".sha")
}

func findBranchHead(api, branch string) (sha string, exists bool, err error) {
	out, err := gh("api", api+"/git/matching-refs/heads/"+branch, "--jq", ".[] | [.ref, .object.sha] | @tsv")
	if err != nil {
		return "", false, err
	}
	wantRef := "refs/heads/" + branch
	for _, line := range strings.Split(out, "\n") {
		ref, obj, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && ref == wantRef && obj != "" {
			return obj, true, nil
		}
	}
	return "", false, nil
}
