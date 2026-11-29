// Package atomicfile 实现原子写文件：无论在何时崩溃，磁盘上保留的始终是完整的旧版本或完整的新版本，
// 绝不会留下半截文件。
package atomicfile

import (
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
