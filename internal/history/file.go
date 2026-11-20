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
)

// header is the first line of the app's file. Each line after it is one
// day: date, bytes sent, bytes received.
const header = "date,up_bytes,down_bytes"

// Read parses the app's file.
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

// Write writes the store in the app's format, oldest day first.
func (s *Store) Write(w io.Writer) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, header)
	for _, d := range s.Days() {
		fmt.Fprintf(bw, "%s,%d,%d\n", d.Date, d.Up, d.Down)
	}
	return bw.Flush()
}

// Source says which file Load read.
type Source int

const (
	// Empty: neither the file nor its backup exists; the store is new.
	Empty Source = iota
	// Primary: the file itself.
	Primary
	// Backup: the file was missing or unreadable and its backup was read.
	Backup
)

// BackupPath is where Save keeps the previous version of path.
func BackupPath(path string) string { return path + ".bak" }

// Load reads the store at path, or its backup when path is missing or
// does not parse. A file that does not parse is renamed aside (path plus
// ".broken-" and a timestamp) so that the next Save cannot overwrite what
// may still be recovered from it; err is non-nil only when there was data
// and none of it could be read.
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

// Save writes the store to path without ever leaving it half written: the
// data goes to a temporary file that is flushed to disk, the current file
// becomes the backup, and the temporary file takes its name. A crash at
// any point leaves the file or its backup whole.
func Save(path string, s *Store) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err = s.Write(f); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(path); err == nil {
		if err := os.Rename(path, BackupPath(path)); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, path)
}
