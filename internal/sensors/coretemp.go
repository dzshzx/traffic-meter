package sensors

// The decoding of Intel's digital thermal sensor readings; the reads are
// in coretemp_windows.go.

// tjMax decodes MSR_TEMPERATURE_TARGET.
func tjMax(raw uint64) (float64, bool) {
	t := (raw >> 16) & 0xFF
	return float64(t), t > 0
}

// coreTemperature decodes IA32_THERM_STATUS against TjMax.
func coreTemperature(raw uint64, tj float64) (float64, bool) {
	if raw&(1<<31) == 0 {
		return 0, false
	}
	return tj - float64((raw>>16)&0x7F), true
}

// summarize is the average and the hottest of the cores' temperatures; ok
// is false when there are none.
func summarize(temps []float64) (s sample, ok bool) {
	if len(temps) == 0 {
		return sample{}, false
	}
	sum := 0.0
	for i, t := range temps {
		sum += t
		if i == 0 || t > s.max {
			s.max = t
		}
	}
	s.v = sum / float64(len(temps))
	return s, true
}
