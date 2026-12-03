package winapp

import (
	"path/filepath"
	"strings"
)

// SamePath 比较两个文件路径在清洗后是否忽略大小写相等。
func SamePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
