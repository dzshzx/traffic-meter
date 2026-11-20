// Package format writes the readings the way the taskbar shows them. The
// rules are TrafficMonitor's for the settings this app keeps fixed: speeds
// in bytes, in the short form ("21K/s"), the unit picked by size, no space
// between a value and its unit. A value that is not there reads "--".
package format

import (
	"fmt"
	"strconv"
)

const (
	kib = 1024
	mib = 1024 * kib
	gib = 1024 * mib
	tib = 1024 * gib
)

// Missing stands for a value the sensor does not have.
const Missing = "--"

// Speed is a rate in bytes a second: tenths of a K below 10K, whole K below
// 1000K, tenths of an M below 1000M, hundredths of a G above.
func Speed(bytesPerSecond uint64) string {
	v := float64(bytesPerSecond)
	switch {
	case bytesPerSecond < 10*kib:
		return fmt.Sprintf("%.1fK/s", v/kib)
	case bytesPerSecond < 1000*kib:
		return fmt.Sprintf("%.0fK/s", v/kib)
	case bytesPerSecond < 1000*mib:
		return fmt.Sprintf("%.1fM/s", v/mib)
	}
	return fmt.Sprintf("%.2fG/s", v/gib)
}

// Temperature is whole degrees Celsius, cut rather than rounded; zero and
// below read as missing, as a sensor that reads nothing reports zero.
func Temperature(celsius float64, ok bool) string {
	if !ok || celsius <= 0 {
		return Missing + "°C"
	}
	return strconv.Itoa(int(celsius)) + "°C"
}

// Frequency is gigahertz with two decimals.
func Frequency(ghz float64, ok bool) string {
	if !ok || ghz < 0 {
		return Missing + "GHz"
	}
	return fmt.Sprintf("%.2fGHz", ghz)
}

// Percent is a whole percentage.
func Percent(p float64, ok bool) string {
	if !ok || p < 0 {
		return Missing + "%"
	}
	return fmt.Sprintf("%.0f%%", p)
}

// Size is an amount of data without a space before the unit, as the
// taskbar shows memory and today's traffic: "49.83GB".
func Size(bytes uint64) string {
	v := float64(bytes)
	switch {
	case bytes < 10*kib:
		return fmt.Sprintf("%.2fKB", v/kib)
	case bytes < mib:
		return fmt.Sprintf("%.1fKB", v/kib)
	case bytes < gib:
		return fmt.Sprintf("%.2fMB", v/mib)
	case bytes < tib:
		return fmt.Sprintf("%.2fGB", v/gib)
	}
	return fmt.Sprintf("%.2fTB", v/tib)
}

// Amount is an amount of data for lists and the tooltip, with a space
// before the unit: whole KB below a megabyte, then two decimals.
func Amount(bytes uint64) string {
	v := float64(bytes)
	switch {
	case bytes < mib:
		return strconv.FormatUint(bytes/kib, 10) + " KB"
	case bytes < gib:
		return fmt.Sprintf("%.2f MB", v/mib)
	case bytes < tib:
		return fmt.Sprintf("%.2f GB", v/gib)
	}
	return fmt.Sprintf("%.2f TB", v/tib)
}
