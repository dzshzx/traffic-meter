// Package atomicfile 实现原子写文件：无论在何时崩溃，磁盘上保留的始终是完整的旧版本或完整的新版本，
// 绝不会留下半截文件。
package atomicfile

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write 将 write 写入的内容保存至 path：先写入 path+".tmp" 并刷盘，再重命名覆盖 path，
// 必要时自动创建目录。若指定了 backup，会先将现有文件重命名为 backup，以保留上一版本。
func Write(path, backup string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err = write(f); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && backup != "" {
		if _, serr := os.Stat(path); serr == nil {
			err = os.Rename(path, backup)
		}
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// ReplaceFile 将 src 原子复制到 target：先将 src 完整写入 target+".tmp" 并刷盘，
// 再清理旧 backup、将现存 target 移作 backup（兼容 Windows 上正在运行的可执行文件不可覆盖但可重命名的特性），
// 最后将临时文件重命名为 target；切换失败时自动尝试将 backup 恢复回 target。
func ReplaceFile(src, target, backup string) error {
	return ReplaceFileVerified(src, target, backup, "")
}

// ReplaceFileVerified 与 ReplaceFile 相同；当 wantSHA256 非空时，在写入目标目录的临时文件时
// 同步流式计算 SHA-256，校验通过后才切换目标文件，避免先校验后复制的 TOCTOU 竞态。
func ReplaceFileVerified(src, target, backup, wantSHA256 string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".tmp"
	_ = os.Remove(tmp)
	defer func() { _ = os.Remove(tmp) }()

	if err := stageFile(src, tmp, wantSHA256); err != nil {
		return err
	}
	movedBackup := false
	if backup != "" {
		_ = os.Remove(backup)
		if _, err := os.Stat(target); err == nil {
			if err := os.Rename(target, backup); err != nil {
				return err
			}
			movedBackup = true
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		if movedBackup {
			_ = os.Rename(backup, target)
		}
		return err
	}
	return nil
}

func stageFile(src, dst, wantSHA256 string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	var w io.Writer = out
	if wantSHA256 != "" {
		w = io.MultiWriter(out, h)
	}
	_, copyErr := io.Copy(w, in)
	var syncErr error
	if copyErr == nil {
		syncErr = out.Sync()
	}
	closeErr := out.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return err
	}
	if wantSHA256 != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(got), []byte(wantSHA256)) != 1 {
			return fmt.Errorf("写入校验 SHA-256 不匹配：实际 %s，预期 %s", got, wantSHA256)
		}
	}
	return nil
}
