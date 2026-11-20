package format

import "testing"

func TestSpeed(t *testing.T) {
	for _, c := range []struct {
		in   uint64
		want string
	}{
		{0, "0.0K/s"},
		{512, "0.5K/s"},
		{10*kib - 1, "10.0K/s"},
		{10 * kib, "10K/s"},
		{21 * kib, "21K/s"},
		{999 * kib, "999K/s"},
		{1000 * kib, "1.0M/s"},
		{25*mib + 300*kib, "25.3M/s"},
		{1000 * mib, "0.98G/s"},
		{3 * gib, "3.00G/s"},
	} {
		if got := Speed(c.in); got != c.want {
			t.Errorf("Speed(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTemperature(t *testing.T) {
	for _, c := range []struct {
		in   float64
		ok   bool
		want string
	}{
		{51.9, true, "51°C"},
		{31, true, "31°C"},
		{0, true, "--°C"},
		{-3, true, "--°C"},
		{60, false, "--°C"},
	} {
		if got := Temperature(c.in, c.ok); got != c.want {
			t.Errorf("Temperature(%v, %v) = %q, want %q", c.in, c.ok, got, c.want)
		}
	}
}

func TestFrequencyAndPercent(t *testing.T) {
	if got := Frequency(4.594, true); got != "4.59GHz" {
		t.Errorf("Frequency = %q", got)
	}
	if got := Frequency(4, false); got != "--GHz" {
		t.Errorf("missing Frequency = %q", got)
	}
	if got := Percent(12.4, true); got != "12%" {
		t.Errorf("Percent = %q", got)
	}
	if got := Percent(0, false); got != "--%" {
		t.Errorf("missing Percent = %q", got)
	}
}

func TestSize(t *testing.T) {
	for _, c := range []struct {
		in   uint64
		want string
	}{
		{2 * kib, "2.00KB"},
		{100 * kib, "100.0KB"},
		{5 * mib, "5.00MB"},
		{4983 * gib / 100, "49.83GB"},
		{2 * tib, "2.00TB"},
	} {
		if got := Size(c.in); got != c.want {
			t.Errorf("Size(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAmount(t *testing.T) {
	for _, c := range []struct {
		in   uint64
		want string
	}{
		{0, "0 KB"},
		{1023 * kib, "1023 KB"},
		{mib + mib/2, "1.50 MB"},
		{20301047 * kib, "19.36 GB"},
		{3 * tib, "3.00 TB"},
	} {
		if got := Amount(c.in); got != c.want {
			t.Errorf("Amount(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
