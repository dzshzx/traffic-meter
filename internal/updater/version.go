// Package updater 实现应用内自更新：多源清单拉取与冲突校验、流式断点重下与 SHA-256 核验、
// 线程安全状态机，以及遵守 Windows 受保护目录规则的原子替换与重启交接。
package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// Semver 表示三段语义化版本号（主版本.次版本.修订号）。
type Semver struct {
	Major int
	Minor int
	Patch int
}

// ParseVersion 解析形如 "X.Y.Z" 或 "vX.Y.Z" 的三段语义化版本号。
func ParseVersion(raw string) (Semver, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Semver{}, fmt.Errorf("无效的版本号 %q", raw)
	}
	var nums [3]int
	for i, part := range parts {
		if !isDigits(part) {
			return Semver{}, fmt.Errorf("无效的版本号 %q", raw)
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return Semver{}, fmt.Errorf("无效的版本号 %q", raw)
		}
		nums[i] = n
	}
	return Semver{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

// String 返回不带 v 前缀的标准三段版本号字符串。
func (v Semver) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare 比较 v 与 other：小于返回 -1，相等返回 0，大于返回 1。
func (v Semver) Compare(other Semver) int {
	switch {
	case v.Major != other.Major:
		return cmpInt(v.Major, other.Major)
	case v.Minor != other.Minor:
		return cmpInt(v.Minor, other.Minor)
	default:
		return cmpInt(v.Patch, other.Patch)
	}
}

// IsDev 报告版本号是否为本地开发占位值 0.0.0。
func (v Semver) IsDev() bool {
	return v.Major == 0 && v.Minor == 0 && v.Patch == 0
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
