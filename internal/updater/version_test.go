package updater

import "testing"

func TestParseVersion(t *testing.T) {
	good := []struct {
		in    string
		want  Semver
		str   string
		isDev bool
	}{
		{"0.0.0", Semver{0, 0, 0}, "0.0.0", true},
		{"0.1.0", Semver{0, 1, 0}, "0.1.0", false},
		{"v1.2.3", Semver{1, 2, 3}, "1.2.3", false},
		{" V10.20.30 ", Semver{10, 20, 30}, "10.20.30", false},
	}
	for _, tc := range good {
		got, err := ParseVersion(tc.in)
		if err != nil {
			t.Fatalf("ParseVersion(%q) 意外失败：%v", tc.in, err)
		}
		if got != tc.want || got.String() != tc.str || got.IsDev() != tc.isDev {
			t.Errorf("ParseVersion(%q) = %+v (str=%q, dev=%v); want %+v", tc.in, got, got.String(), got.IsDev(), tc.want)
		}
	}

	bad := []string{"", "1.2", "1.2.3.4", "1.2.3-rc1", "1.-2.3", "1.+2.3", "a.b.c", "v1..2"}
	for _, in := range bad {
		if _, err := ParseVersion(in); err == nil {
			t.Errorf("ParseVersion(%q) 应返回错误", in)
		}
	}
}

func TestSemverCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"0.10.0", "0.2.0", 1},
		{"1.0.0", "0.99.99", 1},
		{"1.2.3", "1.2.4", -1},
	}
	for _, tc := range cases {
		a, _ := ParseVersion(tc.a)
		b, _ := ParseVersion(tc.b)
		if got := a.Compare(b); got != tc.want {
			t.Errorf("%s.Compare(%s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
