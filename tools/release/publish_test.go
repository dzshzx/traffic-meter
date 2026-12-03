package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseVersion(t *testing.T) {
	tags := []string{"v0.1.0", "v0.2.1", "v0.2.0", "v0.10", "v1.0.0-rc1", "latest"}
	none := func() ([]string, error) {
		t.Error("仅当当前提交已打标签时才应查询已发布 Release")
		return nil, nil
	}
	cases := []struct {
		name      string
		tags      []string
		headTags  []string
		published []string
		bump      string
		dryRun    bool
		want      string
		err       string
	}{
		{"首次无 tag patch 起步 0.1.0", nil, nil, nil, "patch", false, "0.1.0", ""},
		{"首次无 tag minor 起步 0.1.0", []string{"latest"}, nil, nil, "minor", false, "0.1.0", ""},
		{"首次无 tag major 起步 1.0.0", nil, nil, nil, "major", false, "1.0.0", ""},
		{"首次无 tag 非法 bump 失败", nil, nil, nil, "pico", false, "", "unknown bump"},
		{"patch 递增最高 tag", tags, nil, nil, "patch", false, "0.2.2", ""},
		{"minor 重置修订号", tags, nil, nil, "minor", false, "0.3.0", ""},
		{"major 重置次版本与修订号", tags, nil, nil, "major", false, "1.0.0", ""},
		{"版本号按数字大小比较", []string{"v0.9.0", "v0.10.0"}, nil, nil, "patch", false, "0.10.1", ""},
		{"有 tag 无已发布 Release 时续跑", tags, []string{"v0.2.2"}, []string{"v0.2.1"}, "minor", false, "0.2.2", ""},
		{"已发布提交拒绝重复发版", tags, []string{"v0.2.1"}, []string{"v0.2.1"}, "patch", false, "", "已发过版"},
		{"已发布提交 dry-run 预览下一版本", tags, []string{"v0.2.1"}, []string{"v0.2.1"}, "patch", true, "0.2.2", ""},
		{"非法 bump 失败", tags, nil, nil, "pico", false, "", "unknown bump"},
		{"超过 16 位上限失败", []string{"v1.2.65535"}, nil, nil, "patch", false, "", "Windows file version"},
	}
	for _, c := range cases {
		published := none
		if c.headTags != nil {
			published = func() ([]string, error) { return c.published, nil }
		}
		got, _, err := releaseVersion(c.tags, c.headTags, published, c.bump, c.dryRun)
		if got != c.want || (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: got (%q, %v), want (%q, %q)", c.name, got, err, c.want, c.err)
		}
	}
	failing := func() ([]string, error) { return nil, errors.New("offline") }
	if _, _, err := releaseVersion(tags, []string{"v0.2.1"}, failing, "patch", true); err == nil {
		t.Error("查询 Release 列表失败时应返回错误")
	}
}

func fakeGH(t *testing.T, answers map[string]string) *[]string {
	t.Helper()
	var calls []string
	saved := gh
	savedInput := ghWithInput
	t.Cleanup(func() {
		gh = saved
		ghWithInput = savedInput
	})
	dispatch := func(args ...string) (string, error) {
		call := strings.Join(args, " ")
		calls = append(calls, call)
		for key, out := range answers {
			if strings.HasPrefix(call, key) {
				return out, nil
			}
		}
		return "", nil
	}
	gh = dispatch
	ghWithInput = func(_ []byte, args ...string) (string, error) {
		return dispatch(args...)
	}
	return &calls
}

func TestTagCommit(t *testing.T) {
	const sha, other = "c0ffee", "decade"
	refs := "api repos/o/r/git/matching-refs/tags/v0.2.0"
	cases := []struct {
		name    string
		answers map[string]string
		created bool
		err     bool
	}{
		{"缺失标签时创建附注标签", map[string]string{refs: "refs/tags/v0.2.00\tcommit\t" + other, "api repos/o/r/git/tags -f": "7a9"}, true, false},
		{"同提交轻量标签保留", map[string]string{refs: "refs/tags/v0.2.0\tcommit\t" + sha}, false, false},
		{"同提交附注标签保留", map[string]string{refs: "refs/tags/v0.2.0\ttag\t7a9", "api repos/o/r/git/tags/7a9": sha}, false, false},
		{"指向其他提交时报错", map[string]string{refs: "refs/tags/v0.2.0\tcommit\t" + other}, false, true},
	}
	for _, c := range cases {
		calls := fakeGH(t, c.answers)
		err := tagCommit("o/r", "v0.2.0", sha)
		created := strings.Contains(strings.Join(*calls, "\n"), "git/refs -f ref=refs/tags/v0.2.0 -f sha=7a9")
		if (err != nil) != c.err || created != c.created {
			t.Errorf("%s: err=%v, created=%t, calls=%q", c.name, err, created, *calls)
		}
	}
}

func TestDeleteDrafts(t *testing.T) {
	calls := fakeGH(t, map[string]string{"api repos/o/r/releases?": "11\tv0.2.0\n12\tv0.2.1\n13\tv0.2.0"})
	if err := deleteDrafts("o/r", "v0.2.0"); err != nil {
		t.Fatal(err)
	}
	var deleted []string
	for _, call := range *calls {
		if id, ok := strings.CutPrefix(call, "api -X DELETE repos/o/r/releases/"); ok {
			deleted = append(deleted, id)
		}
	}
	if strings.Join(deleted, ",") != "11,13" {
		t.Errorf("仅应删除同标签草稿：%v", deleted)
	}
}

func TestReleaseSummary(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.exe"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, files, err := releaseSummary(dir, "v0.2.0", "c0ffee", true)
	if err != nil {
		t.Fatal(err)
	}
	const sumA = "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb"
	for _, want := range []string{"## Dry run: would release v0.2.0\n", "- source_commit: `c0ffee`\n", "| a.exe | `" + sumA + "` |\n"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary 缺少 %q:\n%s", want, summary)
		}
	}
	if len(files) != 1 || files[0] != filepath.Join(dir, "a.exe") {
		t.Errorf("files %v", files)
	}
}

// TestRepositoryPlaceholder 确保仓内 mygo.json 保持开发占位版本号 0.0.0。
func TestRepositoryPlaceholder(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(), "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Version != "0.0.0" {
		t.Fatalf("mygo.json version = %q, want %q", cfg.Version, "0.0.0")
	}
}
