// wintest runs the module's tests on the Windows host of this WSL machine:
// it cross-compiles each package's test binary and runs it from a fresh
// directory under %TEMP%\traffic-meter-dev, which Kaspersky leaves alone.
// Run it from the repository root: go run ./tools/wintest
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "wintest:", err)
		os.Exit(1)
	}
}

func run(stdout io.Writer) error {
	dev, err := devDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dev, 0o755); err != nil {
		return err
	}
	src, err := os.MkdirTemp(dev, "wintest-")
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "测试目录:", src)
	// Tests read files by paths relative to their package, so copy the tree.
	if err := copyTracked(src); err != nil {
		return err
	}
	list, err := output(windowsEnv, "go", "list", "-f",
		`{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}`, "./...")
	if err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	var failed []string
	packages := 0
	for _, dir := range strings.Split(list, "\n") {
		if dir == "" {
			continue
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		packages++
		if out, err := testPackage(rel, filepath.Join(src, rel)); err != nil {
			failed = append(failed, rel)
			fmt.Fprintf(stdout, "FAIL %s: %v\n%s\n", rel, err, out)
		} else {
			fmt.Fprintln(stdout, "ok  ", rel)
		}
	}
	if packages == 0 {
		return fmt.Errorf("没有找到带测试的包")
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d 个包没过：%s", len(failed), strings.Join(failed, " "))
	}
	return nil
}

// devDir is %TEMP%\traffic-meter-dev as a WSL path.
func devDir() (string, error) {
	cmd := exec.Command("/mnt/c/Windows/System32/cmd.exe", "/c", "echo %TEMP%")
	cmd.Dir = "/mnt/c" // cmd.exe refuses a Linux working directory
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("读 Windows 的 %%TEMP%%：%w", err)
	}
	temp := strings.TrimSpace(string(out))
	if temp == "" || strings.Contains(temp, "%") {
		return "", fmt.Errorf("读不到 Windows 的 %%TEMP%%：%q", temp)
	}
	wsl, err := output(nil, "wslpath", "-u", temp)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(wsl)
	if !strings.HasPrefix(dir, "/mnt/") {
		return "", fmt.Errorf("%%TEMP%% 不在 Windows 盘上：%q", dir)
	}
	return path.Join(dir, "traffic-meter-dev"), nil
}

var windowsEnv = []string{"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0"}

func output(env []string, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func copyTracked(dst string) error {
	files, err := output(nil, "git", "ls-files", "-z")
	if err != nil {
		return err
	}
	for _, f := range strings.Split(files, "\x00") {
		if f == "" {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, f)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// testPackage builds the package's tests for Windows and runs them in dir.
func testPackage(rel, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	exe := filepath.Join(dir, strings.ReplaceAll(rel, string(filepath.Separator), "_")+".test.exe")
	if _, err := output(windowsEnv, "go", "test", "-c", "-o", exe, "./"+rel); err != nil {
		return "", err
	}
	cmd := exec.Command(exe, "-test.count=1", "-test.timeout=3m")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.ReplaceAll(string(out), "\r", ""), err
}
