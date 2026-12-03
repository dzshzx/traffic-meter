package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	thirdparty "github.com/dzshzx/traffic-meter/third_party"
)

const (
	exeName       = "TrafficMeter.exe"
	noticesAsset  = "TrafficMeter-THIRD-PARTY-NOTICES.txt"
	sourceBundle  = "PawnIO.Modules-0.2.10-source.zip"
	versionFormat = `^\d+\.\d+\.\d+$`
)

func portableAsset(version string) string { return "TrafficMeter-v" + version + "-windows.exe" }

// releaseAssets 返回所有待发布的文件名：便携版 EXE、第三方许可声明、PawnIO 源码包及各自 .sha256。
func releaseAssets(version string) []string {
	var names []string
	for _, a := range []string{portableAsset(version), noticesAsset, sourceBundle} {
		names = append(names, a, a+".sha256")
	}
	slices.Sort(names)
	return names
}

// runPackage 将 mygo 构建产物整理为发布资产并写入空目录，同时校验 PE 文件版本、
// 源码包固定哈希与全部 .sha256 文件。
func runPackage(args []string) error {
	fs := flag.NewFlagSet("package", flag.ContinueOnError)
	version := fs.String("version", "", "release version X.Y.Z")
	build := fs.String("build", "", "mygo build output for windows/amd64")
	out := fs.String("out", "", "empty directory for the assets")
	if err := parse(fs, args, "version", "build", "out"); err != nil {
		return err
	}
	if !regexp.MustCompile(versionFormat).MatchString(*version) {
		return fmt.Errorf("version %q is not X.Y.Z", *version)
	}
	if err := emptyDir(*out); err != nil {
		return err
	}
	exe := filepath.Join(*build, exeName)
	if err := checkFileVersion(exe, *version); err != nil {
		return err
	}
	steps := []struct{ from, to string }{
		{exe, portableAsset(*version)},
		{filepath.Join(repoRoot(), "third_party", sourceBundle), sourceBundle},
	}
	for _, s := range steps {
		if err := copyFile(s.from, filepath.Join(*out, s.to)); err != nil {
			return err
		}
	}
	bi, err := buildinfo.ReadFile(exe)
	if err != nil {
		return fmt.Errorf("read build info from %s: %w", exe, err)
	}
	if err := thirdparty.WriteNoticesFor(filepath.Join(*out, noticesAsset), bi); err != nil {
		return fmt.Errorf("export notices: %w", err)
	}
	for _, name := range []string{portableAsset(*version), noticesAsset, sourceBundle} {
		if err := writeChecksum(filepath.Join(*out, name)); err != nil {
			return err
		}
	}
	return checkAssets(*out, *version)
}

// checkAssets 校验 dir 中是否恰好包含全部发布资产、所有校验和文件是否匹配，
// 以及 PawnIO 源码包是否与 NOTICE.md 中固定的 SHA-256 一致。
func checkAssets(dir, version string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	if want := releaseAssets(version); !slices.Equal(names, want) {
		return fmt.Errorf("assets %v, want %v", names, want)
	}
	for _, name := range names {
		if strings.HasSuffix(name, ".sha256") {
			continue
		}
		if err := checkChecksum(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	pinned, err := pinnedSourceHash()
	if err != nil {
		return err
	}
	if got, err := fileHash(filepath.Join(dir, sourceBundle)); err != nil || got != pinned {
		return fmt.Errorf("source bundle hash %s, want the pinned %s (%v)", got, pinned, err)
	}
	return nil
}

func pinnedSourceHash() (string, error) {
	notice, err := os.ReadFile(filepath.Join(repoRoot(), "third_party", "NOTICE.md"))
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile("Source bundle SHA-256 \\| `([0-9a-f]{64})`").FindSubmatch(notice)
	if m == nil {
		return "", errors.New("NOTICE.md has no source bundle SHA-256")
	}
	return string(m[1]), nil
}

func writeChecksum(path string) error {
	sum, err := fileHash(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path+".sha256", []byte(sum+"  "+filepath.Base(path)+"\n"), 0o644)
}

func checkChecksum(path string) error {
	entry, err := os.ReadFile(path + ".sha256")
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`^([0-9a-f]{64})  (.+)$`).FindStringSubmatch(strings.TrimSpace(string(entry)))
	if m == nil || m[2] != filepath.Base(path) {
		return fmt.Errorf("invalid checksum entry for %s: %q", filepath.Base(path), entry)
	}
	if got, err := fileHash(path); err != nil || got != m[1] {
		return fmt.Errorf("checksum mismatch for %s", filepath.Base(path))
	}
	return nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func emptyDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s must be empty: it receives only release assets", dir)
	}
	return nil
}

func repoRoot() string {
	dir, _ := os.Getwd()
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}
