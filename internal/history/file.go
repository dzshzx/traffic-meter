package history

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dzshzx/traffic-meter/internal/atomicfile"
)

// header 是历史流量文件的首行标题。其后每行记录一天的数据：日期、发送字节数、接收字节数。
const header = "date,up_bytes,down_bytes"

// Read 解析本应用的历史流量文件。
func Read(r io.Reader) (*Store, error) {
	s := New()
	sc := bufio.NewScanner(r)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if line == 1 {
			if text != header {
				return nil, fmt.Errorf("第 1 行不是 %q", header)
			}
			continue
		}
		if text == "" {
			continue
		}
		d, err := parseLine(text)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行：%w", line, err)
		}
		if _, dup := s.days[d.Date]; dup {
			return nil, fmt.Errorf("第 %d 行：%s 重复", line, d.Date)
		}
		s.days[d.Date] = d
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if line == 0 {
		return nil, errors.New("文件是空的")
	}
	return s, nil
}

func parseLine(text string) (Day, error) {
	f := strings.Split(text, ",")
	if len(f) != 3 {
		return Day{}, errors.New("应有 3 列")
	}
	t, err := time.Parse(time.DateOnly, f[0])
	if err != nil {
		return Day{}, fmt.Errorf("日期 %q 无效", f[0])
	}
	up, err1 := strconv.ParseUint(f[1], 10, 64)
	down, err2 := strconv.ParseUint(f[2], 10, 64)
	if err1 != nil || err2 != nil {
		return Day{}, errors.New("流量不是非负整数")
	}
	return Day{Date: DateOf(t), Up: up, Down: down}, nil
}

// Write 按本应用格式从最早日期开始写出历史记录。
func (s *Store) Write(w io.Writer) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, header)
	for _, d := range s.Days() {
		fmt.Fprintf(bw, "%s,%d,%d\n", d.Date, d.Up, d.Down)
	}
	return bw.Flush()
}

// Source 表示 Load 实际读取的文件来源。
type Source int

const (
	// Empty 表示主文件与备份文件均不存在，Store 为新建空记录。
	Empty Source = iota
	// Primary 表示读取自历史记录主文件。
	Primary
	// Backup 表示主文件缺失或损坏，已回退读取备份文件。
	Backup
)

// BackupPath 返回 Save 用于保存上一版本备份的路径。
func BackupPath(path string) string { return path + ".bak" }

// Load 读取 path 处的历史记录；若主文件缺失或无法解析，则尝试读取备份文件。
// 无法解析的主文件会被重命名移出（在 path 后追加 ".broken-" 与时间戳），
// 以免下次 Save 覆盖尚可抢救的数据；仅当原本存在数据但全部无法读取时 err 才非 nil。
func Load(path string, now time.Time) (*Store, Source, error) {
	s, errPrimary := loadFile(path)
	if errPrimary == nil {
		return s, Primary, nil
	}
	b, errBackup := loadFile(BackupPath(path))
	primaryMissing := errors.Is(errPrimary, os.ErrNotExist)
	if !primaryMissing {
		_ = os.Rename(path, path+".broken-"+now.Format("20060102-150405"))
	}
	switch {
	case errBackup == nil:
		return b, Backup, nil
	case primaryMissing && errors.Is(errBackup, os.ErrNotExist):
		return New(), Empty, nil
	case primaryMissing:
		return New(), Empty, fmt.Errorf("读取 %s 失败：%w", BackupPath(path), errBackup)
	}
	return New(), Empty, fmt.Errorf("读取 %s 失败：%w", path, errPrimary)
}

func loadFile(path string) (*Store, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return Read(f)
}

// Save 将 Store 原子写入 path，同时把原文件保留为备份（见 atomicfile 包）：
// 无论在何时崩溃，主文件或备份文件至少有一份完整可用。
func Save(path string, s *Store) error {
	return atomicfile.Write(path, BackupPath(path), s.Write)
}
