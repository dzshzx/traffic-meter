package sensors

// Intel 数字热传感器读数的解码逻辑；实际读取位于 coretemp_windows.go。

// tjMax 解码 MSR_TEMPERATURE_TARGET 寄存器值。
func tjMax(raw uint64) (float64, bool) {
	t := (raw >> 16) & 0xFF
	return float64(t), t > 0
}

// coreTemperature 根据 TjMax 解码 IA32_THERM_STATUS 寄存器值。
func coreTemperature(raw uint64, tj float64) (float64, bool) {
	if raw&(1<<31) == 0 {
		return 0, false
	}
	return tj - float64((raw>>16)&0x7F), true
}

// summarize 计算全部核心温度的平均值与最高温度；若切片为空则 ok 为 false。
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
